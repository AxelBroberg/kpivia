// Trial and contact forms (#192). Progressive enhancement: the endpoints come from the build config
// (data-endpoint / action); without them the page shows a mailto link instead of a form.
for (const form of document.querySelectorAll('form[data-kform]')) {
  const status = form.querySelector('.kstatus');
  const button = form.querySelector('button[type=submit]');
  const say = (msg, ok) => { status.textContent = msg; status.className = 'kstatus ' + (ok ? 'ok' : 'err'); };
  form.addEventListener('submit', async (e) => {
    e.preventDefault();
    if (!form.checkValidity()) { say(form.dataset.invalid, false); form.querySelector(':invalid')?.focus(); return; }
    if (form.elements.website.value) { say(form.dataset.done, true); return; } // honeypot: pretend success
    const data = Object.fromEntries(new FormData(form));
    delete data.consent;
    button.disabled = true;
    say(form.dataset.sending, true);
    try {
      const trial = form.dataset.kform === 'trial';
      const res = await fetch(trial ? form.dataset.endpoint : form.action, trial
        ? { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ email: data.email, company: data.company, website: '' }), referrerPolicy: 'no-referrer', credentials: 'omit' }
        : { method: 'POST', headers: { Accept: 'application/json' }, body: new URLSearchParams(data), referrerPolicy: 'no-referrer', credentials: 'omit' });
      if (res.ok) { say(form.dataset.done, true); form.reset(); window.turnstile?.reset(); }
      else if (res.status === 429) say(form.dataset.rate ?? form.dataset.error, false);
      else if (res.status === 503 && form.dataset.cap) say(form.dataset.cap, false);
      else if (res.status === 400 || res.status === 422) say(form.dataset.invalid, false);
      else say(form.dataset.error, false);
    } catch {
      say(form.dataset.error, false);
    } finally {
      button.disabled = false;
    }
  });
}

// Close the open menu or language list on outside click or Escape.
const closers = [...document.querySelectorAll('.bar details')];
document.addEventListener('click', (e) => closers.forEach((d) => { if (d.open && !d.contains(e.target)) d.open = false; }));
document.addEventListener('keydown', (e) => { if (e.key === 'Escape') closers.forEach((d) => { d.open = false; }); });
