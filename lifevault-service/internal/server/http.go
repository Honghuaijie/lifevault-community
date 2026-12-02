package server

import (
	"bytes"
	"io"
	nethttp "net/http"

	v1 "lifevault-service/api/all-pb-go/v1"
	"lifevault-service/internal/biz"
	"lifevault-service/internal/conf"
	"lifevault-service/internal/handler"
	"lifevault-service/internal/service"

	"github.com/go-kratos/kratos/v2/log"
	"github.com/go-kratos/kratos/v2/middleware/recovery"
	"github.com/go-kratos/kratos/v2/middleware/validate"
	"github.com/go-kratos/kratos/v2/transport/http"
	"github.com/gorilla/handlers"
)

func NewHTTPServer(c *conf.Server, authConf *conf.Auth, checker biz.ActiveAccountChecker, authSvc *service.AuthService, planSvc *service.PlanService, eventSvc *service.EventService, mediaSvc *service.MediaService, logger log.Logger) *http.Server {
	opts := []http.ServerOption{
		// 给kratos的http服务注册一个“统一错误处理函数”--只要业务层返回err，都会调用这个方法
		http.ErrorEncoder(errorEncoder),
		http.Middleware(
			requestLogMiddleware(logger),
			authMiddleware(authConf, checker),
			recovery.Recovery(),
			validate.Validator(),
		),
		http.Filter(corsFilter(serverHTTPConfig(c)), requestBodyLimitFilter, newLoginGuardFilter(authConf, logger)),
	}
	if c != nil && c.Http != nil {
		if c.Http.Network != "" {
			opts = append(opts, http.Network(c.Http.Network))
		}
		if c.Http.Addr != "" {
			opts = append(opts, http.Address(c.Http.Addr))
		}
		if c.Http.Timeout != nil {
			opts = append(opts, http.Timeout(c.Http.Timeout.AsDuration()))
		}
	}

	srv := http.NewServer(opts...)
	v1.RegisterAuthHTTPServer(srv, authSvc)
	v1.RegisterPlanHTTPServer(srv, planSvc)
	v1.RegisterEventHTTPServer(srv, eventSvc)
	v1.RegisterMediaHTTPServer(srv, mediaSvc)
	srv.Route("").GET("/health", handler.HealthCheckHandler)
	log.NewHelper(logger).Info("http routes registered")
	return srv
}

const maxJSONBodyBytes int64 = 1 << 20

func requestBodyLimitFilter(next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		if r.ContentLength > maxJSONBodyBytes {
			nethttp.Error(w, "request body too large", nethttp.StatusRequestEntityTooLarge)
			return
		}
		if r.Body != nil {
			body, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBodyBytes+1))
			if err != nil {
				nethttp.Error(w, "invalid request body", nethttp.StatusBadRequest)
				return
			}
			if int64(len(body)) > maxJSONBodyBytes {
				nethttp.Error(w, "request body too large", nethttp.StatusRequestEntityTooLarge)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			r.ContentLength = int64(len(body))
		}
		next.ServeHTTP(w, r)
	})
}

func serverHTTPConfig(c *conf.Server) *conf.Server_HTTP {
	if c == nil {
		return nil
	}
	return c.Http
}

func corsFilter(c *conf.Server_HTTP) http.FilterFunc {
	allowedOrigins := []string{}
	if c != nil {
		allowedOrigins = c.AllowedOrigins
	}
	if len(allowedOrigins) == 0 {
		return func(next nethttp.Handler) nethttp.Handler {
			return next
		}
	}
	return handlers.CORS(
		handlers.AllowedHeaders([]string{"X-Requested-With", "Content-Type", "Authorization"}),
		handlers.AllowedMethods([]string{"GET", "POST", "HEAD", "OPTIONS"}),
		handlers.AllowedOrigins(allowedOrigins),
		handlers.AllowCredentials(),
	)
}
