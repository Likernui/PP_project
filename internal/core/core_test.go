package core

import "testing"

// проверяем подготовку карточки устройства к регистрации
func TestDevice(t *testing.T) {
	cases := []struct {
		name      string
		device    Device
		wantState string
		wantErr   error
	}{
		{"состояние по умолчанию", Device{Name: " Принтер ", Location: " 204 "}, Ready, nil},
		{"списанное устройство", Device{Name: "ПК", Location: "101", State: Retired}, Retired, nil},
		{"пустое название", Device{Name: " ", Location: "101"}, Ready, ErrInput},
		{"пустой кабинет", Device{Name: "ПК", Location: " "}, Ready, ErrInput},
		{"уже в ремонте", Device{Name: "ПК", Location: "101", State: InRepair}, InRepair, ErrInput},
	}
	for _, test := range cases {
		device := test.device
		err := device.Prepare()

		// сверяем ошибку и состояние карточки после подготовки
		if err != test.wantErr || device.State != test.wantState {
			t.Errorf("%s: состояние %q, ошибка %v; ожидали %q и %v",
				test.name, device.State, err, test.wantState, test.wantErr)
		}
		// для принтера проверяем, что пробелы по краям названия и кабинета удалены
		if test.device.Name == " Принтер " && (device.Name != "Принтер" || device.Location != "204") {
			t.Errorf("%s: ожидали название и кабинет без пробелов: %+v", test.name, device)
		}
	}
}

// проверяем подготовку заявки и допуск устройства к ремонту
func TestRepairRequest(t *testing.T) {
	cases := []struct {
		name    string
		ticket  Ticket
		wantErr error
	}{
		{"новая заявка", Ticket{DeviceID: 42, Description: " нет печати "}, nil},
		{"нулевой ID", Ticket{DeviceID: 0, Description: "нет печати"}, ErrInput},
		{"отрицательный ID", Ticket{DeviceID: -1, Description: "поломка"}, ErrInput},
		{"пустое описание", Ticket{DeviceID: 42, Description: "  "}, ErrInput},
	}
	for _, test := range cases {
		ticket := test.ticket
		err := ticket.Prepare()

		// сверяем результат проверки данных заявки
		if err != test.wantErr {
			t.Errorf("%s: получили %v, ожидали %v", test.name, err, test.wantErr)
		}
		// для корректной заявки проверяем начальный статус и очищенное описание
		if test.wantErr == nil && (ticket.Status != Open || ticket.Description != "нет печати") {
			t.Errorf("%s: ожидали открытую заявку с очищенным описанием: %+v", test.name, ticket)
		}
	}

	// исправное устройство должно пройти проверку
	if err := CheckState(Ready); err != nil {
		t.Errorf("исправное устройство должно пройти проверку: %v", err)
	}
	for _, state := range []string{Retired, InRepair, "unknown"} {
		// для остальных состояний ожидаем отказ
		if err := CheckState(state); err != ErrConflict {
			t.Errorf("состояние %q: получили %v, ожидали %v", state, err, ErrConflict)
		}
	}
}

// проверяем разрешённые и запрещённые переходы статуса заявки
func TestTransitions(t *testing.T) {
	cases := []struct {
		name      string
		from      string
		to        string
		result    string
		wantEvent string
		wantErr   error
	}{
		{"начать ремонт", Open, Working, "", "", nil},
		{"завершить ремонт", Working, Done, " заменили ролик ", Completed, nil},
		{"завершить до начала", Open, Done, "готово", "", ErrConflict},
		{"начать повторно", Working, Working, "", "", ErrConflict},
		{"начать завершённый ремонт", Done, Working, "", "", ErrConflict},
		{"завершить повторно", Done, Done, "готово", "", ErrConflict},
		{"завершить без результата", Working, Done, "  ", "", ErrInput},
		{"начать с результатом", Open, Working, "итог", "", ErrInput},
		{"неизвестный статус", Open, "other", "", "", ErrInput},
	}
	for _, test := range cases {
		ticket := Ticket{Status: test.from}
		before := ticket
		event, err := ticket.Advance(test.to, test.result)

		// сверяем имя события и ошибку перехода
		if event != test.wantEvent || err != test.wantErr {
			t.Errorf("%s: событие %q, ошибка %v; ожидали %q и %v",
				test.name, event, err, test.wantEvent, test.wantErr)
		}
		// проверяем, что при отказе карточка сохранила прежние значения
		if test.wantErr != nil && ticket != before {
			t.Errorf("%s: заявка изменилась после отказа: %+v", test.name, ticket)
		}
		// при успехе ожидаем запрошенный статус
		if test.wantErr == nil && ticket.Status != test.to {
			t.Errorf("%s: получили статус %q, ожидали %q", test.name, ticket.Status, test.to)
		}
		// после завершения проверяем, что результат сохранён без пробелов по краям
		if test.wantEvent == Completed && ticket.Result != "заменили ролик" {
			t.Errorf("%s: ожидали результат без пробелов: %q", test.name, ticket.Result)
		}
	}
}

// проверяем, какое состояние устройства соответствует событию ремонта
func TestEvents(t *testing.T) {
	cases := []struct {
		name      string
		event     Event
		wantState string
		wantErr   error
	}{
		{"открытие ремонта", Event{ID: 1, DeviceID: 42, Kind: Opened}, InRepair, nil},
		{"завершение ремонта", Event{ID: 2, DeviceID: 42, Kind: Completed}, Ready, nil},
		{"нулевой ID события", Event{ID: 0, DeviceID: 42, Kind: Opened}, "", ErrInput},
		{"нулевой ID устройства", Event{ID: 2, DeviceID: 0, Kind: Opened}, "", ErrInput},
		{"неизвестный вид", Event{ID: 2, DeviceID: 42, Kind: "other"}, "", ErrInput},
	}
	for _, test := range cases {
		state, err := test.event.State()
		// сверяем новое состояние устройства и ошибку обработки
		if state != test.wantState || err != test.wantErr {
			t.Errorf("%s: состояние %q, ошибка %v; ожидали %q и %v",
				test.name, state, err, test.wantState, test.wantErr)
		}
	}
}
