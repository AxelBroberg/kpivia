// Contact form preview: nothing is sent anywhere. Replace when #192 is wired up.
const form = document.getElementById('contact-form');
if (form) {
  form.addEventListener('submit', (e) => {
    e.preventDefault();
    const status = document.getElementById('form-status');
    if (!form.reportValidity()) return;
    if (form.elements.website.value) return; // honeypot
    status.textContent = status.dataset.done;
  });
}

// Close the open menu or language list on outside click or Escape.
const closers = [...document.querySelectorAll('.bar details')];
document.addEventListener('click', (e) => closers.forEach((d) => { if (d.open && !d.contains(e.target)) d.open = false; }));
document.addEventListener('keydown', (e) => { if (e.key === 'Escape') closers.forEach((d) => { d.open = false; }); });
