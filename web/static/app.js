(() => {
  const $ = (selector) => document.querySelector(selector);
  const authView = $('#auth-view');
  const dashboard = $('#dashboard');
  const form = $('#auth-form');
  for (const input of form.querySelectorAll('input')) {
    input.addEventListener('invalid', () => {
      const field = input.id === 'username' ? 'имя пользователя' : 'пароль';
      input.setCustomValidity(input.validity.valueMissing
        ? `Введите ${field}.`
        : `Введите ${field} длиной от ${input.minLength} до ${input.maxLength} символов.`);
    });
    input.addEventListener('input', () => input.setCustomValidity(''));
  }
  let mode = 'login';
  let chart;
  let pollTimer;
  const setMode = (next) => {
    mode = next;
    document.querySelectorAll('.auth-tab').forEach((tab) => tab.classList.toggle('active', tab.dataset.mode === mode));
    $('#auth-title').textContent = mode === 'login' ? 'С возвращением!' : 'Создайте аккаунт';
    $('#auth-description').textContent = mode === 'login' ? 'Войдите, чтобы увидеть параметры полёта.' : 'Зарегистрируйтесь, чтобы увидеть телеметрию МКС.';
    $('#auth-submit').innerHTML = `${mode === 'login' ? 'Войти' : 'Создать аккаунт'} <span>→</span>`;
    $('#password').autocomplete = mode === 'login' ? 'current-password' : 'new-password';
    $('#auth-error').textContent = '';
  };
  document.querySelectorAll('.auth-tab').forEach((tab) => tab.addEventListener('click', () => setMode(tab.dataset.mode)));
  const showDashboard = async () => {
    try {
      const response = await fetch('/api/me');
      if (!response.ok) throw new Error('Войдите, чтобы продолжить.');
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
      if (!response.ok) {
        const message = await response.text();
        $('#auth-error').textContent = message.trim() || 'Не удалось выполнить запрос.';
        return;
      }
      form.reset(); await showDashboard();
    } catch (_) { $('#auth-error').textContent = 'Не удалось связаться с сервером.'; }
    finally { button.disabled = false; }
  });
  $('#logout').addEventListener('click', async () => { await fetch('/api/logout', { method: 'POST' }); clearInterval(pollTimer); showDashboard(); });
  $('#range').addEventListener('change', refresh);
  async function refresh() {
    const to = new Date(); const from = new Date(to.getTime() - Number($('#range').value) * 3600000);
    try {
      const response = await fetch(`/api/measurements?from=${encodeURIComponent(from.toISOString())}&to=${encodeURIComponent(to.toISOString())}`);
      if (response.status === 401) { clearInterval(pollTimer); await showDashboard(); return; }
      if (!response.ok) throw new Error('Не удалось загрузить измерения.');
      const records = await response.json();
      const latest = records[records.length - 1];
      if (latest) {
        $('#altitude').textContent = latest.altitude.toLocaleString('ru-RU', { minimumFractionDigits: 1, maximumFractionDigits: 1 }); $('#velocity').textContent = latest.velocity.toLocaleString('ru-RU', { maximumFractionDigits: 0 });
        $('#latitude').textContent = latest.latitude.toLocaleString('ru-RU', { minimumFractionDigits: 2, maximumFractionDigits: 2 }); $('#longitude').textContent = latest.longitude.toLocaleString('ru-RU', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
        $('#last-updated').textContent = `Обновлено в ${new Date(latest.timestamp).toLocaleTimeString('ru-RU')}`;
      }
      $('#chart-empty').classList.toggle('hidden', records.length > 0);
      if (typeof Chart !== 'undefined') drawChart(records);
    } catch (_) { $('#last-updated').textContent = 'Не удалось загрузить измерения.'; }
  }
  function drawChart(records) {
    const labels = records.map((record) => new Date(record.timestamp).toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' }));
    const data = {
      labels,
      datasets: [
        { label: 'Высота (км)', data: records.map((r) => r.altitude), borderColor: '#57d7c0', backgroundColor: 'rgba(87,215,192,.08)', borderWidth: 2, pointRadius: 0, tension: .3, fill: true, yAxisID: 'y' },
        { label: 'Скорость (км/ч)', data: records.map((r) => r.velocity), borderColor: '#8998ff', borderWidth: 2, pointRadius: 0, tension: .3, yAxisID: 'y1' }
      ]
    };
    const options = { locale: 'ru-RU', responsive: true, maintainAspectRatio: false, interaction: { mode: 'index', intersect: false }, plugins: { legend: { labels: { color: '#a4b2c3', usePointStyle: true, boxWidth: 7, padding: 22 } } }, scales: { x: { ticks: { color: '#718196', maxTicksLimit: 8 }, grid: { color: 'rgba(143,163,187,.08)' } }, y: { position: 'left', title: { display: true, text: 'км', color: '#718196' }, ticks: { color: '#718196' }, grid: { color: 'rgba(143,163,187,.08)' } }, y1: { position: 'right', title: { display: true, text: 'км/ч', color: '#718196' }, ticks: { color: '#718196' }, grid: { drawOnChartArea: false } } } };
    if (chart) { chart.data = data; chart.options = options; chart.update(); }
    else chart = new Chart($('#flight-chart'), { type: 'line', data, options });
  }
  showDashboard();
})();
