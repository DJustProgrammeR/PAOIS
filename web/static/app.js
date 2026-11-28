(() => {
  const $ = (selector) => document.querySelector(selector);
  const authView = $('#auth-view');
  const dashboard = $('#dashboard');
  const form = $('#auth-form');
  let mode = 'login';
  let chart;
  let pollTimer;
  const setMode = (next) => {
    mode = next;
    document.querySelectorAll('.auth-tab').forEach((tab) => tab.classList.toggle('active', tab.dataset.mode === mode));
    $('#auth-title').textContent = mode === 'login' ? 'Welcome back' : 'Create your account';
    $('#auth-description').textContent = mode === 'login' ? 'Sign in to explore flight metrics.' : 'Register to access the ISS dashboard.';
    $('#auth-submit').innerHTML = `${mode === 'login' ? 'Sign in' : 'Create account'} <span>→</span>`;
    $('#password').autocomplete = mode === 'login' ? 'current-password' : 'new-password';
    $('#auth-error').textContent = '';
  };
  document.querySelectorAll('.auth-tab').forEach((tab) => tab.addEventListener('click', () => setMode(tab.dataset.mode)));
  const showDashboard = async () => {
    try {
      const response = await fetch('/api/me');
      if (!response.ok) throw new Error('Sign in to continue.');
      const user = await response.json();
      $('#account-name').textContent = user.name;
      $('#logout').classList.remove('hidden');
      authView.classList.add('hidden'); dashboard.classList.remove('hidden');
      await refresh(); clearInterval(pollTimer); pollTimer = setInterval(refresh, 10000);
    } catch (_) {
      dashboard.classList.add('hidden'); authView.classList.remove('hidden'); $('#logout').classList.add('hidden');
    }
  };
  form.addEventListener('submit', async (event) => {
    event.preventDefault(); $('#auth-error').textContent = '';
    const button = $('#auth-submit'); button.disabled = true;
    try {
      const response = await fetch(`/api/${mode === 'login' ? 'login' : 'register'}`, {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: $('#username').value, password: $('#password').value })
      });
      if (!response.ok) { const message = await response.text(); throw new Error(message.trim() || 'Request failed.'); }
      form.reset(); await showDashboard();
    } catch (error) { $('#auth-error').textContent = error.message; }
    finally { button.disabled = false; }
  });
  $('#logout').addEventListener('click', async () => { await fetch('/api/logout', { method: 'POST' }); clearInterval(pollTimer); showDashboard(); });
  $('#range').addEventListener('change', refresh);
  async function refresh() {
    const to = new Date(); const from = new Date(to.getTime() - Number($('#range').value) * 3600000);
    try {
      const response = await fetch(`/api/measurements?from=${encodeURIComponent(from.toISOString())}&to=${encodeURIComponent(to.toISOString())}`);
      if (response.status === 401) { clearInterval(pollTimer); await showDashboard(); return; }
      if (!response.ok) throw new Error('Unable to load measurements.');
      const records = await response.json();
      const latest = records[records.length - 1];
      if (latest) {
        $('#altitude').textContent = latest.altitude.toFixed(1); $('#velocity').textContent = latest.velocity.toLocaleString(undefined, { maximumFractionDigits: 0 });
        $('#latitude').textContent = latest.latitude.toFixed(2); $('#longitude').textContent = latest.longitude.toFixed(2);
        $('#last-updated').textContent = `Last received ${new Date(latest.timestamp).toLocaleTimeString()}`;
      }
      $('#chart-empty').classList.toggle('hidden', records.length > 0);
      if (typeof Chart !== 'undefined') drawChart(records);
    } catch (error) { $('#last-updated').textContent = error.message; }
  }
  function drawChart(records) {
    const labels = records.map((record) => new Date(record.timestamp).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }));
    const data = {
      labels,
      datasets: [
        { label: 'Altitude (km)', data: records.map((r) => r.altitude), borderColor: '#57d7c0', backgroundColor: 'rgba(87,215,192,.08)', borderWidth: 2, pointRadius: 0, tension: .3, fill: true, yAxisID: 'y' },
        { label: 'Velocity (km/h)', data: records.map((r) => r.velocity), borderColor: '#8998ff', borderWidth: 2, pointRadius: 0, tension: .3, yAxisID: 'y1' }
      ]
    };
    const options = { responsive: true, maintainAspectRatio: false, interaction: { mode: 'index', intersect: false }, plugins: { legend: { labels: { color: '#a4b2c3', usePointStyle: true, boxWidth: 7, padding: 22 } } }, scales: { x: { ticks: { color: '#718196', maxTicksLimit: 8 }, grid: { color: 'rgba(143,163,187,.08)' } }, y: { position: 'left', title: { display: true, text: 'km', color: '#718196' }, ticks: { color: '#718196' }, grid: { color: 'rgba(143,163,187,.08)' } }, y1: { position: 'right', title: { display: true, text: 'km/h', color: '#718196' }, ticks: { color: '#718196' }, grid: { drawOnChartArea: false } } } };
    if (chart) { chart.data = data; chart.options = options; chart.update(); }
    else chart = new Chart($('#flight-chart'), { type: 'line', data, options });
  }
  showDashboard();
})();
