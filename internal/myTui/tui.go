package myTui

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
	"uptime-monitor/internal/storage"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// максимальное количество строк хранения в окне логов
const linesAmount = 100

var (
	tuiApplication *tview.Application
	logCh          = make(chan string, 10)
	loggerOnce     sync.Once
	appOnce        sync.Once
	proxyLogger    = &SwitchableWriter{}
	wg             sync.WaitGroup
	doneCh         = make(chan struct{})
)

func NewApp() *tview.Application {
	appOnce.Do(func() {
		tuiApplication = tview.NewApplication()
	})

	return tuiApplication
}

// SwitchableWriter тип, позволяющий переключать writer в slog
type SwitchableWriter struct {
	mu     sync.Mutex
	Target io.Writer
}

func (s *SwitchableWriter) Write(p []byte) (n int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Target.Write(p)
}

func (s *SwitchableWriter) SetTarget(w io.Writer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Target = w
}

func GetProxyLogger() *SwitchableWriter {
	loggerOnce.Do(func() {
		proxyLogger = &SwitchableWriter{Target: NewLogWriter()}
	})

	return proxyLogger
}

// ChannelWriter writer, который пишет логи в канал
type ChannelWriter struct {
	ch chan string
}

func (cw ChannelWriter) Write(p []byte) (n int, err error) {
	// Отправляем копию данных в канал как строку
	// обязательно копируем, так как слайс p может переиспользоваться
	cw.ch <- string(p)
	return len(p), nil
}

func NewLogWriter() *ChannelWriter {
	return &ChannelWriter{ch: logCh}
}

func Run(mainChan chan struct{}) {
	allLogsReadCh := make(chan struct{})
	app := NewApp()

	mainStorage := storage.NewStorage()
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	addMonitorUrl := fmt.Sprintf("http://localhost:%s/monitors", port)

	// таблица для данных из мониторов
	table := tview.NewTable().
		SetFixed(1, 0).
		SetSeparator('|').
		SetBorders(false) //.
	//SetSelectable(true, false) появится бегунок, если раскомментить
	table.SetBorder(true).SetTitle(" Monitors")

	// textview для логов
	logs := tview.NewTextView().
		SetDynamicColors(true).
		SetScrollable(true).
		SetChangedFunc(func() { app.Draw() }) // Авто-скролл вниз при добавлении текста
	logs.ScrollToEnd() // чтобы логи ехали вниз
	logs.SetBorder(true).SetTitle(" System Logs ")
	logs.SetMaxLines(linesAmount)

	// функция обновления таблицы
	updateTable := func() {
		table.Clear()
		// Шапка
		headers := []string{"URL", "STATUS", "LAST CHECK", "DURATION", "LAST RESP CODE", "NEXT CHECK", "ERRS", "LAST ERROR"}
		for c, h := range headers {
			cell := tview.NewTableCell("[yellow]" + h).
				SetSelectable(false).
				SetAlign(tview.AlignCenter) // выравнивание заголовков по центру

			// растягиваем колонки URL (индекс 0) и Last Error (индекс 7)
			if c == 0 || c == 7 {
				cell.SetExpansion(1)
			}

			table.SetCell(0, c, cell)
		}

		// Данные
		for r, m := range mainStorage.GetSnapshotsOfAll() {
			historyLen := len(m.ItHistory)
			if historyLen == 0 {
				continue
			}
			lastErr := ""
			if m.FailAmount > 0 {
				for i := historyLen - 1; i >= 0; i-- {
					if m.ItHistory[i].ReceivedSiteErr == nil && m.ItHistory[i].ReceivedNetErr == nil {
						continue
					}
					if m.ItHistory[i].ReceivedSiteErr != nil {
						lastErr = m.ItHistory[i].ReceivedSiteErr.Error()
						break
					}
					if m.ItHistory[i].ReceivedNetErr != nil {
						lastErr = m.ItHistory[i].ReceivedNetErr.Error()
						break
					}
				}
			}

			color := "green"
			if m.Status == "DOWN" {
				color = "red"
			}

			row := r + 1

			lastHistory := m.ItHistory[historyLen-1]
			table.SetCell(row, 0, tview.NewTableCell(m.Url).SetExpansion(1))
			table.SetCell(
				row,
				1,
				tview.NewTableCell(fmt.Sprintf("[%s]%s", color, m.Status)).SetAlign(tview.AlignCenter),
			)
			table.SetCell(
				row,
				2,
				tview.NewTableCell(m.LastCheckTime.Format("15:04:05")).SetAlign(tview.AlignCenter),
			)
			table.SetCell(
				row,
				3,
				tview.NewTableCell(
					fmt.Sprintf("%v", lastHistory.RequestDuration.Round(time.Millisecond)),
				).SetAlign(tview.AlignCenter),
			)
			respColor := "green"
			if m.LastRespCode == 0 || m.LastRespCode >= http.StatusBadRequest {
				respColor = "red"
			}
			table.SetCell(
				row,
				4,
				tview.NewTableCell(fmt.Sprintf("[%s]%d", respColor, m.LastRespCode)).SetAlign(tview.AlignCenter),
			)
			table.SetCell(
				row,
				5,
				tview.NewTableCell(m.NextCheckTime.Format("15:04:05")).SetAlign(tview.AlignCenter),
			)
			errAmColor := "green"
			if m.FailAmount > 0 {
				errAmColor = "red"
			}
			table.SetCell(
				row,
				6,
				tview.NewTableCell(fmt.Sprintf("[%s]%d", errAmColor, m.FailAmount)).SetAlign(tview.AlignCenter),
			)
			table.SetCell(row, 7, tview.NewTableCell("[gray]"+lastErr).SetExpansion(1))
		}
	}

	// Обертка для grid и модального окна
	pages := tview.NewPages()

	// настройка Grid
	grid := tview.NewGrid().
		SetRows(0, 10).                         // Верхняя часть резиновая, нижняя (логи) — 10 строк
		SetColumns(0).                          // На всю ширину
		AddItem(table, 0, 0, 1, 1, 0, 0, true). // Фокус на таблице
		AddItem(logs, 1, 0, 1, 1, 0, 0, true)

	// Добавляем grid на страницы
	pages.AddPage("main", grid, true, true)

	form := tview.NewForm()
	// Функция создания формы добавления монитора
	showAddForm := func(addMonitorUrl string) {
		form.Clear(true) // Удаляет все поля и кнопки перед созданием новых
		form.SetBorder(true).SetTitle(" Add New Monitor ").SetRect(0, 0, 50, 10)

		// Поля ввода
		form.AddInputField("URL", "https://", 30, nil, nil).
			AddInputField("Interval (sec)", "30", 10, nil, nil)

		// Кнопка "Add"
		form.AddButton("Add", func() {
			u := form.GetFormItem(0).(*tview.InputField).GetText()
			i := form.GetFormItem(1).(*tview.InputField).GetText()

			// отправка POST запроса для добавления монитора в Scheduler
			go func(url, interval string) {
				bodyStr := fmt.Sprintf(`{"url":"%s","interval":%s}`, url, interval)
				resp, err := http.Post(
					addMonitorUrl,
					"application/json",
					strings.NewReader(bodyStr),
				)
				if err != nil {
					slog.Error("Add monitor from TUI error", "err", err.Error())
					return
				}

				// для того, чтобы сохранился keep-alive, нужно вычитать body
				_, err = io.Copy(io.Discard, resp.Body)
				if err != nil {
					slog.Error("Copy resp body TUI error", "err", err.Error())
				}
				err = resp.Body.Close()
				if err != nil {
					slog.Error("Close resp body TUI error", "err", err.Error())
				}
			}(u, i)

			pages.RemovePage("add_form") // Закрыть окно
			app.SetFocus(table)          // Вернуть фокус на таблицу
		})

		// Кнопка "Cancel"
		form.AddButton("Cancel", func() {
			pages.RemovePage("add_form")
			app.SetFocus(table)
		})

		// Центрируем форму
		modal := tview.NewGrid().
			SetColumns(0, 50, 0).
			SetRows(0, 12, 0).
			AddItem(form, 1, 1, 1, 1, 0, 0, true)

		pages.AddPage("add_form", modal, true, true)
	}

	//todo сделать модалку для Delete монитора

	// чтение логов из канала и запись их в textView
	wg.Add(1)
	go func() {
		defer wg.Done()
		for log := range logCh {
			var (
				color string
				err   error
			)

			switch {
			case strings.Contains(log, "level=ERROR"):
				color = "red"
			case strings.Contains(log, "level=WARN"):
				color = "yellow"
			}

			app.QueueUpdateDraw(func() {
				if color == "" {
					_, err = logs.Write([]byte(log + "\n"))
				} else {
					_, err = logs.Write([]byte(colorize(log, color) + "\n"))
				}
			})

			if err != nil {
				slog.Error("Write log to TUI error", "err", err.Error())
				continue
			}

			logs.ScrollToEnd() //прокручиваем вниз после добавления текста
		}
		slog.Info("Logs are read")
		close(allLogsReadCh)
	}()

	// Обновление таблицы раз в секунду
	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				app.QueueUpdateDraw(func() {
					updateTable()
				})

			case <-allLogsReadCh: // Остановка по завершению логов
				slog.Info("Refresh is stopped")
				return
			}
		}
	}()

	// перехват нажатия клавиш "+", tab и ctrl+C
	app.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch {
		case event.Rune() == '+':
			showAddForm(addMonitorUrl)
			return nil

		case event.Key() == tcell.KeyTab || event.Key() == tcell.KeyBacktab:
			// Проверяем, на чем сейчас фокус
			currentFocus := app.GetFocus()
			// Если где-то на форме, то принудительно ставим его на первый input
			if isInsideForm(currentFocus) {
				form.InputHandler()(event, nil)
				return nil // Поглощаем событие, чтобы оно не улетело в логи/таблицу
			} else if currentFocus == table {
				app.SetFocus(logs)
			} else if currentFocus == logs {
				app.SetFocus(table)
			}
			return nil

		case event.Key() == tcell.KeyCtrlC:
			proxyLogger = GetProxyLogger()
			proxyLogger.SetTarget(os.Stdout)
			close(mainChan)
			return nil
		default:
			return event
		}
	})

	// запускаем
	if err := app.SetRoot(pages, true).Run(); err != nil {
		panic(err)
	}
}

func colorize(text, color string) string {
	return fmt.Sprintf("[%s]%s[white]", color, text)
}

func isInsideForm(p tview.Primitive) bool {
	switch p.(type) {
	// Проверяем, принадлежит ли этот элемент форме.
	case *tview.InputField, *tview.TextArea, *tview.Button, *tview.DropDown, *tview.Checkbox:
		return true
	}
	return false
}

func Shutdown() {
	app := NewApp()

	app.Stop()
	//т.к. до остановки app логи будут в его буфере, то 2 нижние лога не напишутся в консоли,
	//если их написать в main, потому пишу их тут
	slog.Info("🛑 Starting to stop application...")
	slog.Info("  → Stopping TUI...")

	// закрываем канал с логами (останавливается горутина чтения логов)
	close(logCh)
	go func() {
		wg.Wait()
		close(doneCh)
	}()
	select {
	case <-doneCh:
		slog.Info("All logs have been read in TUI.")
	case <-time.After(2 * time.Second):
		slog.Info("Logs have not been read in TUI within 2 seconds.")
	}

	// останавливаем TUI
	app.Stop()

	slog.Info("TUI was stopped successfully")
}
