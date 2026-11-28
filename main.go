package main

import (
	"context"
	"net/http"
	"os"

	"payment_service/middleware"
	"payment_service/servicelog"

	gctrace "github.com/msys/go-common/trace"

	"github.com/beego/beego/v2/client/orm"
	"github.com/beego/beego/v2/core/logs"
	beego "github.com/beego/beego/v2/server/web"
	beecontext "github.com/beego/beego/v2/server/web/context"
	"github.com/beego/beego/v2/server/web/filter/cors"
	_ "github.com/go-sql-driver/mysql"
	_ "payment_service/routers"
)

func main() {
	// Single-format structured logging: everything (new service logs AND the legacy
	// beego `logs.*` calls) flows through slog as JSON on stdout. File logging
	// (../logs/payment_service.log) was removed.
	level := getenv("PAYMENT_LOG_LEVEL", "")
	if level == "" {
		if v, err := beego.AppConfig.String("loglevel"); err == nil && v != "" {
			level = v
		} else {
			level = "info"
		}
	}
	gctrace.Configure(level, "json")

	// Route legacy beego logs through the slog JSON adapter (no call-site changes
	// for the remaining non-migrated calls).
	logs.Reset()
	logs.Register("slogjson", func() logs.Logger { return &servicelog.SlogJSONAdapter{} })
	logs.SetLogger("slogjson", "")
	logs.SetLevel(logs.LevelDebug) // slog performs final level filtering

	sqlConn, err := beego.AppConfig.String("sqlconn")
	if err != nil {
		gctrace.Logger(context.Background(), "payment_service").Error("failed to load sqlconn")
		os.Exit(1)
	}
	orm.RegisterDataBase("default", "mysql", sqlConn)

	// CORS is intentionally unchanged (see TRACING.md: browser callers).
	beego.InsertFilter("*", beego.BeforeRouter, cors.Allow(&cors.Options{
		AllowOrigins:     []string{"http://localhost:3000", "http://localhost:8000", "http://13.40.60.131", "http://13.40.60.131:8001", "http://167.86.115.44:8002", "makufoodsltd.net", "makufoodsltd.com", "https://makufoodsltd.net", "https://www.makufoodsltd.net", "https://www.makufoodsltd.com", "https://makufoodsltd.com", "https://admin.bridgeafrica.group"},
		AllowMethods:     []string{"PUT", "PATCH", "POST", "GET", "DELETE"},
		AllowHeaders:     []string{"Origin", "Content-Type", "X-Requested-With"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
	}))

	if beego.BConfig.RunMode == "dev" {
		beego.BConfig.WebConfig.DirectoryIndex = true
		beego.BConfig.WebConfig.StaticDir["/swagger"] = "swagger"
	}
	// Beego SQL debugging emits query arguments, which may include PII.
	// Keep it disabled in every environment, including production.
	orm.Debug = false
	if os.Getenv("ORM_DEBUG") == "true" {
		gctrace.Logger(context.Background(), "payment_service").Warn("ORM_DEBUG ignored to protect query values")
	}

	// Tracing middleware owns panic recovery and access logging. Disable Beego's
	// built-in recover/access-log so we don't double-handle or duplicate logs.
	beego.BConfig.RecoverPanic = false
	beego.BConfig.Log.AccessLogs = false

	serviceName, _ := beego.AppConfig.String("appname")
	if serviceName == "" {
		serviceName = "payment_service"
	}
	cfg := middleware.Config{ServiceName: serviceName}
	beego.InsertFilter("*", beego.BeforeExec, func(c *beecontext.Context) {
		if st := gctrace.FromState(c.Request.Context()); st != nil {
			if route, ok := c.Input.GetData("RouterPattern").(string); ok {
				st.MatchedRoute = route
			}
		}
	})

	// Outer wrapper: tracing runs outside Beego's handler (before routing), so it
	// also covers 404s, early filter responses, and panics.
	beego.RunWithMiddleWares("", func(next http.Handler) http.Handler {
		return middleware.Middleware(next, cfg)
	})
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
