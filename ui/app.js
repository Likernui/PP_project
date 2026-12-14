const find = selector => document.querySelector(selector)
const dialog = find('dialog')
const form = find('form')
const list = find('#list')
const labels = {
  ready: 'Исправно', retired: 'Списано', in_repair: 'В ремонте',
  open: 'Открыта', in_progress: 'В работе', completed: 'Завершена'
}
let devices = []
let repairs = []
let tickets = false
let version = 0

async function request(path, method = 'GET', body) {
  const response = await fetch(path, {
    method, headers: {'Content-Type': 'application/json'}, body: JSON.stringify(body)
  })
  if (response.status === 409) throw Error('Состояние изменилось или уже есть активная заявка. Обновите список.')
  if (!response.ok) throw Error('Ошибка ' + response.status + '. Проверьте данные и доступность сервисов.')
  return response.json()
}

function element(tag, text, className = '') {
  const node = document.createElement(tag)
  node.className = className
  node.textContent = text
  return node
}

function draw() {
  const items = tickets ? repairs : devices
  list.replaceChildren()
  if (!items.length) {
    list.append(element('div', tickets ? 'Заявок пока нет' : 'Добавьте первое устройство', 'empty'))
    return
  }
  const header = element('div', '', 'row head')
  header.append(element('span', tickets ? 'Заявка и устройство' : 'Устройство'),
    element('span', tickets ? 'Поломка и результат' : 'Местоположение'),
    element('span', tickets ? 'Статус' : 'Состояние'))
  list.append(header)
  for (const item of [...items].reverse()) {
    const row = element('div', '', 'row')
    const device = tickets ? devices.find(d => d.id === item.device_id) : item
    const name = element('b', device?.name || 'Устройство')
    name.append(element('small', tickets ? 'Заявка №' + item.id + ' · Устройство №' + item.device_id : '№' + item.id))
    const detail = element('div', tickets ? item.description : item.location, 'detail')
    if (item.result) detail.append(element('small', 'Результат — ' + item.result))
    const state = item.status || item.state
    row.append(name, detail, element('span', labels[state], 'tag ' + state))
    const action = {ready:'Создать заявку', open:'Начать ремонт', in_progress:'Завершить'}[state]
    if (action) {
      const button = element('button', action)
      button.onclick = () => showForm(state, item)
      row.append(button)
    }
    list.append(row)
  }
}

async function refresh() {
  const current = ++version
  try {
    const [equipment, requests] = await Promise.all([request('/devices'), request('/repairs')])
    if (current !== version) return
    const changed = !list.children.length || JSON.stringify([devices, repairs]) !== JSON.stringify([equipment, requests])
    devices = equipment
    repairs = requests
    find('#error').textContent = ''
    if (changed) draw()
  } catch (error) {
    if (current === version) find('#error').textContent = error.message
  }
}

function switchTab(value) {
  tickets = value
  find('#devices').setAttribute('aria-pressed', String(!tickets))
  find('#repairs').setAttribute('aria-pressed', String(tickets))
  find('#title').textContent = tickets ? 'Заявки на ремонт' : 'Оборудование'
  find('#add').textContent = tickets ? '+ Создать заявку' : '+ Добавить устройство'
  draw()
}

function showForm(mode, item) {
  const fields = find('#fields')
  const submit = find('#submit')
  fields.replaceChildren()
  find('form p').textContent = ''
  const titles = {new:'Добавить устройство', ready:'Создать заявку', open:'Начать ремонт', in_progress:'Завершить ремонт'}
  find('h2').textContent = titles[mode]
  submit.textContent = titles[mode]
  submit.disabled = false
  function field(label, name, type = 'input') {
    const wrapper = element('label', label)
    const control = document.createElement(type)
    control.name = name
    control.required = true
    wrapper.append(control)
    fields.append(wrapper)
    return control
  }
  if (mode === 'new') {
    field('Название', 'name')
    field('Местоположение', 'location')
    field('Состояние', 'state', 'select').append(new Option('Исправно','ready'), new Option('Списано','retired'))
  } else if (mode === 'ready') {
    const select = field('Устройство', 'device_id', 'select')
    for (const d of devices.filter(d => d.state === 'ready')) {
      select.add(new Option('№' + d.id + ' · ' + d.name + ' · ' + d.location, d.id))
    }
    if (item) select.value = item.id
    if (!select.length) {
      fields.replaceChildren(element('p','Нет доступных устройств. Добавьте исправное устройство на вкладке «Оборудование».'))
      submit.disabled = true
    } else field('Описание поломки', 'description', 'textarea')
  } else {
    fields.append(element('p', 'Заявка №' + item.id + ' · ' + item.description))
    if (mode === 'in_progress') field('Результат ремонта', 'result', 'textarea')
  }
  form.onsubmit = async event => {
    event.preventDefault()
    if (submit.disabled) return
    const data = Object.fromEntries(new FormData(form))
    if (Object.values(data).some(value => !value.trim())) {
      find('form p').textContent = 'Заполните все поля.'
      return
    }
    submit.disabled = true
    find('#close').disabled = true
    try {
      if (mode === 'new') await request('/devices','POST',data)
      else if (mode === 'ready') {
        data.device_id = Number(data.device_id)
        await request('/repairs','POST',data)
      } else {
        data.status = mode === 'open' ? 'in_progress' : 'completed'
        await request('/repairs/' + item.id,'PATCH',data)
      }
      await refresh()
      switchTab(mode !== 'new')
      dialog.close()
    } catch (error) {
      find('form p').textContent = error.message
      refresh()
    } finally {
      submit.disabled = false
      find('#close').disabled = false
    }
  }
  dialog.showModal()
}

find('#devices').onclick = () => switchTab(false)
find('#repairs').onclick = () => switchTab(true)
find('#add').onclick = () => showForm(tickets ? 'ready' : 'new')
find('#close').onclick = () => dialog.close()
dialog.oncancel = event => { if (find('#close').disabled) event.preventDefault() }
refresh()
setInterval(refresh, 3000)
