const createForm = document.querySelector('#create');
const searchForm = document.querySelector('#search');
const numberInput = document.querySelector('#number');
const card = document.querySelector('#shipment');
const empty = document.querySelector('#empty');
const notice = document.querySelector('#notice');
const advance = document.querySelector('#advance');
const controls = document.querySelectorAll('input, button');
const nextStatus = { 'Принято': 'В пути', 'В пути': 'Доставлено' };
const formatTime = new Intl.DateTimeFormat('ru', { dateStyle: 'short', timeStyle: 'short' });
let selected;

async function request(path, data) {
  const options = data === undefined ? undefined : {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(data),
  };
  const response = await fetch(path, options);
  if (!response.ok) {
    const messages = {
      400: 'Проверьте введённые данные.',
      404: 'Отправление не найдено.',
      409: 'Статус уже изменился.',
    };
    const error = new Error(messages[response.status] || 'Сервис временно недоступен. Повторите попытку.');
    error.status = response.status;
    throw error;
  }
  return response.json();
}

function showNotice(message = '', isError = false) {
  notice.textContent = message;
  notice.hidden = !message;
  notice.classList.toggle('error', isError);
}

async function run(action) {
  controls.forEach(control => { control.disabled = true; });
  showNotice('Загрузка…');
  try {
    await action();
    showNotice();
  } catch (error) {
    showNotice(error instanceof TypeError ? 'Не удалось подключиться к сервису.' : error.message, true);
  } finally {
    controls.forEach(control => { control.disabled = false; });
  }
}

function showTracking(tracking) {
  numberInput.value = tracking.tracking_number;
  document.querySelector('#tracking-number').textContent = tracking.tracking_number;
  document.querySelector('#current-status').textContent = tracking.current_status;
  document.querySelector('#history').replaceChildren(...tracking.history.map(entry => {
    const row = document.createElement('li');
    const status = document.createElement('span');
    const time = document.createElement('time');
    status.textContent = entry.status;
    time.dateTime = entry.time;
    time.textContent = formatTime.format(new Date(entry.time));
    row.append(status, time);
    return row;
  }));
  empty.hidden = true;
  card.hidden = false;
}

async function openShipment(shipment) {
  const tracking = await request('/api/tracking/' + encodeURIComponent(shipment.tracking_number));
  selected = { shipment, tracking };
  document.querySelector('#route-origin').textContent = shipment.route.origin;
  document.querySelector('#route-destination').textContent = shipment.route.destination;
  const next = nextStatus[tracking.current_status];
  advance.hidden = !next;
  advance.textContent = next ? 'Следующий статус — ' + next : '';
  showTracking(tracking);
}

function clearCard() {
  selected = undefined;
  card.hidden = true;
  empty.hidden = false;
}

createForm?.addEventListener('submit', event => {
  event.preventDefault();
  const data = Object.fromEntries(new FormData(createForm));
  run(async () => {
    clearCard();
    const shipment = await request('/api/shipments', data);
    // Keep the number available for retry even when tracking is down.
    numberInput.value = shipment.tracking_number;
    createForm.reset();
    await openShipment(shipment);
  });
});

searchForm.addEventListener('submit', event => {
  event.preventDefault();
  const number = numberInput.value.trim();
  run(async () => {
    clearCard();
    if (!number) throw new Error('Введите трек-номер.');
    const encodedNumber = encodeURIComponent(number);
    if (createForm) {
      const shipment = await request('/api/shipments/' + encodedNumber);
      await openShipment(shipment);
    } else {
      showTracking(await request('/api/tracking/' + encodedNumber));
    }
  });
});

advance?.addEventListener('click', () => {
  const { shipment, tracking } = selected;
  run(async () => {
    try {
      await request('/api/tracking/' + encodeURIComponent(shipment.tracking_number) + '/events',
        { status: nextStatus[tracking.current_status] });
    } catch (error) {
      // Refresh if another request already advanced the shipment.
      if (error.status === 409) await openShipment(shipment);
      throw error;
    }
    await openShipment(shipment);
  });
});
