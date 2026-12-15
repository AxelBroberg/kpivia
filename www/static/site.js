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
