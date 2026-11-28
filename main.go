package main

import (
	"os"

	"payment_service/gatewaylog"
	"payment_service/logging"
	"payment_service/middleware"

	_ "payment_service/routers"

	beeLogger "github.com/beego/bee/v2/logger"
	"github.com/beego/beego/v2/client/orm"
	"github.com/beego/beego/v2/core/logs"
	beego "github.com/beego/beego/v2/server/web"
	"github.com/beego/beego/v2/server/web/filter/cors"
	_ "github.com/go-sql-driver/mysql"
)

func main() {
	// Structured JSON logging via log/slog, on STDOUT ONLY (no log file —
	// capture/rotation belongs to the process manager, see README.md).
	// Level: LOG_LEVEL env, then the `loglevel` key in conf/app.conf, then
	// info. The per-request access line is never level-filtered.
	logging.Init()

	sqlConn, err := beego.AppConfig.String("sqlconn")
	if err != nil {
		beeLogger.Log.Fatal("%s")
	}
	orm.RegisterDataBase("default", "mysql", sqlConn)

	// Legacy (un-migrated) logs.* calls flow through the slog JSON adapter,
	// which emits ONLY the level and file:line — never the message text
	// (legacy call sites may embed PII or secrets).
	logs.Register("slogjson", func() logs.Logger {
		return &gatewaylog.SlogJSONAdapter{}
	})
	logs.EnableFuncCallDepth(true)
	logs.SetLogger("slogjson", "")
	// Beego's built-in dev access line logs at Debug; suppress it — this
	// service emits exactly one structured access line per request via the
	// middleware below.
	logs.SetLevel(logs.LevelInformational)

	// Disable beego's built-in panic recovery: in dev mode it renders stack
	// traces to the client. middleware.Trace owns recovery now: panics are
	// logged with the trace IDs and the client gets a JSON 500 envelope
	// without any stack. (StopRun/Abort sentinel handling is preserved.)
	beego.BConfig.RecoverFunc = nil

	// ORM SQL debugging prints full SQL including parameter values (PII:
	// phone numbers, account numbers). Off by default; refused in prod.
	if os.Getenv("LOG_ORM_DEBUG") == "true" {
		if beego.BConfig.RunMode == "prod" {
			logging.Logger().Warn("LOG_ORM_DEBUG refused: orm.Debug is not allowed in prod runmode")
		} else {
			orm.Debug = true
		}
	}

	beego.InsertFilter("*", beego.BeforeRouter, cors.Allow(&cors.Options{
		AllowOrigins:     []string{"http://localhost:3000", "http://localhost:8000", "http://13.40.60.131", "http://13.40.60.131:8001", "http://167.86.115.44:8002", "makufoodsltd.net", "makufoodsltd.com", "https://makufoodsltd.net", "https://www.makufoodsltd.net", "https://www.makufoodsltd.com", "https://makufoodsltd.com", "https://admin.bridgeafrica.group"},
		AllowMethods:     []string{"PUT", "PATCH", "POST", "GET", "DELETE"},
		AllowHeaders:     []string{"Origin", "Content-Type", "X-Requested-With"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
	}))

	// Record the matched route pattern for the access-log line. Requests
	// that match no route log route "unmatched".
	beego.InsertFilter("*", beego.BeforeExec, middleware.RoutePattern())

	if beego.BConfig.RunMode == "dev" {
		beego.BConfig.WebConfig.DirectoryIndex = true
		beego.BConfig.WebConfig.StaticDir["/swagger"] = "swagger"
	}

	logging.Logger().Info("Starting service",
		"port", beego.BConfig.Listen.HTTPPort,
		"runmode", beego.BConfig.RunMode,
	)

	// middleware.Trace wraps the WHOLE beego handler: it validates and
	// propagates the gateway tracing headers (X-Session-Id, X-Trace-Id,
	// X-Request-Id), sets X-Request-Id / X-Trace-Id on every response,
	// recovers panics into a JSON 500 envelope and writes the single
	// access-log line — including for panics, early responses and static
	// files. Requests without the headers (health checks, direct calls)
	// keep working: IDs are generated.
	beego.RunWithMiddleWares("", middleware.Trace)
}
