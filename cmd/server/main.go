package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
	"uptime-monitor/internal/handlers"
	"uptime-monitor/internal/myTui"
	"uptime-monitor/internal/worker"
)

type mainServer struct {
	port   string
	server *http.Server
}

func (s mainServer) start() {
	// Теперь логируем как белые люди
	slog.Info("Starting server",
		"port", s.port,
		"environment", os.Getenv("ENV"),
	)
	go func() {
		err := s.server.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("Server failed to start", "error", err)
			os.Exit(1)
		}
	}()
}
func (s mainServer) stop(ctx context.Context) error {
	slog.Info("  → Stopping HTTP server...")
	var err error
	if err = s.server.Shutdown(ctx); err != nil {
		slog.Error("Server shutdown error", "err", err)
		slog.Error("Force close")
		err = s.server.Close()
		if err != nil {
			slog.Error("Close of server error", "err", err)
		}
	}

	return err
}

type scheduler struct{}

func (s scheduler) start(stopSchedulerCh chan struct{}) {
	slog.Info("Starting scheduler")
	go func() {
		worker.NewScheduler().Run(stopSchedulerCh)
	}()
	slog.Info("Starting worker pool")
	go func() {
		worker.Pool()
	}()
	slog.Info("Starting result handler")
	go func() {
		worker.ResultHandler()
	}()
}

func (s scheduler) stop(stopSchedulerCh chan struct{}) {
	slog.Info("  → Stopping Scheduler and worker pool...")
	close(stopSchedulerCh)
}

type tui struct{}

func (t tui) start(ctx context.Context, stop context.CancelFunc) {
	slog.Info("Starting TUI")
	go func() {
		myTui.Run(ctx, stop)
	}()
}
func (t tui) stop() error {
	slog.Info("  → Stopping TUI...")
	myTui.Shutdown()

	return nil
}

// app Структура приложения со всеми зависимостями
type app struct {
	server        mainServer
	sch           scheduler
	mainTiu       tui
	mu            sync.Mutex
	errorsCounter int
}

func (a *app) start(ctx context.Context, stop context.CancelFunc, stopSchedulerCh chan struct{}) {
	a.server.start()
	a.sch.start(stopSchedulerCh)
	a.mainTiu.start(ctx, stop)
}

func (a *app) stop(ctx context.Context, stopSchedulerCh chan struct{}) {
	var err error
	slog.Info("🛑 Starting to stop application...")

	// Выключаем tui, ожидаем, пока он допишет текущий лог, переключаем вывод логов в StdOut
	if err = a.mainTiu.stop(); err != nil {
		a.mu.Lock()
		a.errorsCounter++
		a.mu.Unlock()
	}

	// Перестаем принимать новые мониторы для отслеживания
	if err = a.server.stop(ctx); err != nil {
		a.mu.Lock()
		a.errorsCounter++
		a.mu.Unlock()
		slog.Info("  → HTTP server is stopped.")
	}

	// Ждем завершения активных задач
	//в scheduler в select сработает информация от канала stopSchedulerCh
	//scheduler закроет jobCh и остановит ticker
	//worker pool увидит, что jobCh закрыт, вычитает его и закроет канал resCh
	//response handler увидит, что resCh закрыт, проверит все что осталось и закончит работу
	a.sch.stop(stopSchedulerCh)
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	proxyLogger := myTui.GetProxyLogger()

	// Настройка логгера (делаем один раз при старте)
	logger := slog.New(slog.NewTextHandler(proxyLogger, &slog.HandlerOptions{
		Level: slog.LevelInfo,
		// Добавляем исходный файл и строку для дебага
		AddSource: true,
	}))
	slog.SetDefault(logger)

	middlewares := Chain(RecoveryMiddleware, LoggingMiddleware, CORSMiddleware)

	mux := http.NewServeMux()
	mux.HandleFunc("/monitors", handlers.HandleMonitors)
	mux.HandleFunc("/monitors/", handlers.HandleMonitorByID)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	mainApp := &app{
		server: mainServer{
			port: port,
			server: &http.Server{
				Addr:    ":" + port,
				Handler: middlewares(mux),
			},
		},
		sch:     scheduler{},
		mainTiu: tui{},
	}

	stopSchedulerCh := make(chan struct{})
	mainApp.start(ctx, stop, stopSchedulerCh)

	// Ждем сигнал завершения
	sig := <-ctx.Done()
	slog.Warn("Got system signal", "signal", sig)
	slog.Warn("Starting graceful shutdown...")

	// Создаем контекст с таймаутом для shutdown
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelShutdown()

	// переключаем логгер на Stdout
	proxyLogger.SetTarget(os.Stdout)

	mainApp.stop(shutdownCtx, stopSchedulerCh)
	if mainApp.errorsCounter > 0 {
		slog.Warn("Graceful shutdown failed", "errors amount", mainApp.errorsCounter)
	} else {
		slog.Info("Shutdown complete successfully")
	}
}
