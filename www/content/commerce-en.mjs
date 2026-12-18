// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Copy for the Business trial, talk-to-us form and checkout (#192). English and Swedish only;
// the other site languages show the English text (lang-tagged), like the legal pages.
export default {
  trial: {
    title: 'Business trial',
    lead: 'Request a free 30-day Business licence key. We email it to you. No payment details needed.',
    email: 'Work email', company: 'Company', submit: 'Request trial key',
    consent: 'I understand how my data is used (see the privacy policy).',
    sending: 'Sending...',
    done: 'Thank you. If the address can receive a key, it arrives by email shortly. Check your spam folder. Each address gets one trial key.',
    errInvalid: 'Please enter a valid work email and your company name.',
    errRate: 'Too many requests from your network. Please try again in an hour, or email us.',
    errCap: 'We have reached today\'s trial limit. Please try again tomorrow, or email us.',
    errGeneric: 'Something went wrong and nothing was sent. Please try again, or email us.',
    noscript: 'The trial form needs JavaScript. Without it, email us and we will send a key.',
    fallback: 'Online trial requests are not open yet. Email us and we will send a trial key.',
    mailSubject: 'Business trial key request',
    mailBody: 'Please send a 30-day Business trial key.\n\nCompany:\nEmail:',
    mailLink: 'Email us',
  },
  contact: {
    heading: 'Talk to us',
    name: 'Name', email: 'Email', company: 'Company (optional)', topic: 'I would like to',
    topics: ['Talk to someone', 'Ask about Business or Enterprise', 'Ask a question'],
    message: 'Message', send: 'Send',
    consent: 'I understand how my data is used (see the privacy policy).',
    sending: 'Sending...',
    done: 'Thank you. We have received your message and will reply by email.',
    errInvalid: 'Please fill in your name, a valid email and your message, and accept the privacy notice.',
    errGeneric: 'Something went wrong and nothing was sent. Please try again, or email us.',
    fallback: 'The online form is not open yet. Email us and we will get back to you.',
    mailSubject: 'Question about Kpivia',
    mailLink: 'Email us',
    trialLink: 'Want to try Business first? Request a 30-day trial key.',
  },
  checkout: {
    heading: 'Business',
    text: 'Start a 30-day trial, buy Business online, or talk to us first.',
    trial: 'Request a 30-day trial',
    buy: 'Buy Business',
    buyNote: 'You are sent to our payment provider. The licence key is emailed after payment.',
    talk: 'Talk to us',
    noBuy: 'Online purchase is not open yet. Contact us to buy Business.',
  },
};
