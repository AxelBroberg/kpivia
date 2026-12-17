// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

package auth

import (
	"context"
	"fmt"
	"strings"
	"time"

	kmail "github.com/AxelBroberg/kpivia/internal/platform/mail"
)

// acceptLanguageFrom returns the Accept-Language header of the request in
// ctx, so that emails to a person who has not chosen a language can follow
// their browser.
func acceptLanguageFrom(ctx context.Context) string {
	if r, ok := RequestFromContext(ctx); ok {
		return r.Header.Get("Accept-Language")
	}
	return ""
}

// emailLanguages are the catalogues emails are written in. Regional variants
// (nl-BE, fr-BE, de-BE) use their parent's text.
var emailLanguages = []string{"en", "sv", "de", "fr", "nl"}

func baseLanguage(tag string) string {
	base, _, _ := strings.Cut(tag, "-")
	for _, l := range emailLanguages {
		if strings.EqualFold(base, l) {
			return l
		}
	}
	return ""
}

// pickLanguage chooses the email language: the person's saved language, else
// the first supported language of the Accept-Language header, else the
// instance default, else English.
func pickLanguage(saved, acceptLanguage, instanceDefault string) string {
	if l := baseLanguage(saved); l != "" {
		return l
	}
	for _, part := range strings.Split(acceptLanguage, ",") {
		tag, _, _ := strings.Cut(strings.TrimSpace(part), ";")
		if l := baseLanguage(tag); l != "" && tag != "*" {
			return l
		}
	}
	if l := baseLanguage(instanceDefault); l != "" {
		return l
	}
	return "en"
}

type emailText struct {
	inviteSubject, inviteBody string // %[1]s name, %[2]s product, %[3]s link, %[4]s lifetime
	resetSubject, resetBody   string // %[1]s name, %[2]s product, %[3]s link, %[4]s lifetime
}

var emailTexts = map[string]emailText{
	"en": {
		inviteSubject: "You're invited to %[2]s",
		inviteBody:    "Hello %[1]s,\n\nYou have been invited to %[2]s. Open this link to choose a password and sign in:\n\n%[3]s\n\nThe link works once and expires in %[4]s.\n",
		resetSubject:  "Reset your %[2]s password",
		resetBody:     "Hello %[1]s,\n\nSomeone, hopefully you, asked to reset your %[2]s password. Open this link to choose a new one:\n\n%[3]s\n\nThe link works once and expires in %[4]s. If you did not ask for this, ignore this email; your password stays the same.\n",
	},
	"sv": {
		inviteSubject: "Du har blivit inbjuden till %[2]s",
		inviteBody:    "Hej %[1]s,\n\nDu har blivit inbjuden till %[2]s. Öppna länken för att välja lösenord och logga in:\n\n%[3]s\n\nLänken fungerar en gång och går ut om %[4]s.\n",
		resetSubject:  "Återställ ditt lösenord för %[2]s",
		resetBody:     "Hej %[1]s,\n\nNågon, förhoppningsvis du, har bett om att få återställa ditt lösenord för %[2]s. Öppna länken för att välja ett nytt:\n\n%[3]s\n\nLänken fungerar en gång och går ut om %[4]s. Om du inte har bett om detta kan du bortse från mejlet; ditt lösenord ändras inte.\n",
	},
	"de": {
		inviteSubject: "Einladung zu %[2]s",
		inviteBody:    "Hallo %[1]s,\n\nSie wurden zu %[2]s eingeladen. Öffnen Sie diesen Link, um ein Passwort zu wählen und sich anzumelden:\n\n%[3]s\n\nDer Link funktioniert nur einmal und läuft in %[4]s ab.\n",
		resetSubject:  "Passwort für %[2]s zurücksetzen",
		resetBody:     "Hallo %[1]s,\n\njemand, hoffentlich Sie, hat das Zurücksetzen Ihres Passworts für %[2]s angefordert. Öffnen Sie diesen Link, um ein neues Passwort zu wählen:\n\n%[3]s\n\nDer Link funktioniert nur einmal und läuft in %[4]s ab. Wenn Sie das nicht angefordert haben, ignorieren Sie diese E-Mail; Ihr Passwort bleibt unverändert.\n",
	},
	"fr": {
		inviteSubject: "Invitation à %[2]s",
		inviteBody:    "Bonjour %[1]s,\n\nVous êtes invité(e) à rejoindre %[2]s. Ouvrez ce lien pour choisir un mot de passe et vous connecter :\n\n%[3]s\n\nLe lien ne fonctionne qu'une fois et expire dans %[4]s.\n",
		resetSubject:  "Réinitialisez votre mot de passe %[2]s",
		resetBody:     "Bonjour %[1]s,\n\nQuelqu'un, sans doute vous, a demandé la réinitialisation de votre mot de passe %[2]s. Ouvrez ce lien pour en choisir un nouveau :\n\n%[3]s\n\nLe lien ne fonctionne qu'une fois et expire dans %[4]s. Si vous n'êtes pas à l'origine de cette demande, ignorez ce message ; votre mot de passe reste inchangé.\n",
	},
	"nl": {
		inviteSubject: "Je bent uitgenodigd voor %[2]s",
		inviteBody:    "Hallo %[1]s,\n\nJe bent uitgenodigd voor %[2]s. Open deze link om een wachtwoord te kiezen en in te loggen:\n\n%[3]s\n\nDe link werkt één keer en verloopt over %[4]s.\n",
		resetSubject:  "Stel je %[2]s-wachtwoord opnieuw in",
		resetBody:     "Hallo %[1]s,\n\nIemand, hopelijk jij, heeft gevraagd je %[2]s-wachtwoord opnieuw in te stellen. Open deze link om een nieuw wachtwoord te kiezen:\n\n%[3]s\n\nDe link werkt één keer en verloopt over %[4]s. Als je dit niet hebt aangevraagd, negeer dan deze e-mail; je wachtwoord blijft hetzelfde.\n",
	},
}

var units = map[string][3]string{ // days, hours, minutes
	"en": {"days", "hours", "minutes"},
	"sv": {"dagar", "timmar", "minuter"},
	"de": {"Tagen", "Stunden", "Minuten"},
	"fr": {"jours", "heures", "minutes"},
	"nl": {"dagen", "uur", "minuten"},
}

// lifetime renders d like humanDuration, in the given language.
func lifetime(lang string, d time.Duration) string {
	u := units[lang]
	switch {
	case d >= 48*time.Hour:
		return fmt.Sprintf("%d %s", int(d.Hours()/24), u[0])
	case d >= 2*time.Hour:
		return fmt.Sprintf("%d %s", int(d.Hours()), u[1])
	default:
		return fmt.Sprintf("%d %s", int(d.Minutes()), u[2])
	}
}

func (s *Service) inviteMessage(to, name, link, saved string) kmail.Message {
	lang := pickLanguage(saved, "", s.cfg.DefaultLanguage)
	t, life := emailTexts[lang], lifetime(lang, s.cfg.InviteTTL)
	return kmail.Message{
		To:      to,
		Subject: fmt.Sprintf(t.inviteSubject, name, s.cfg.ProductName, link, life),
		Text:    fmt.Sprintf(t.inviteBody, name, s.cfg.ProductName, link, life),
	}
}

func (s *Service) resetMessage(to, name, link, saved, acceptLanguage string) kmail.Message {
	lang := pickLanguage(saved, acceptLanguage, s.cfg.DefaultLanguage)
	t, life := emailTexts[lang], lifetime(lang, s.cfg.ResetTTL)
	return kmail.Message{
		To:      to,
		Subject: fmt.Sprintf(t.resetSubject, name, s.cfg.ProductName, link, life),
		Text:    fmt.Sprintf(t.resetBody, name, s.cfg.ProductName, link, life),
	}
}
