/*
Copyright 2025 Richard Kosegi

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package config

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/spf13/pflag"
)

var (
	ErrListenAddressMissing = errors.New("server.listen_address is required")
	ErrCorsBadMaxAge        = errors.New("invalid value of CORS max_age")
)

const (
	DefaultMetricPath = "/metrics"
)

func (t *TLSConfig) BindFlags(prefix string, pf *pflag.FlagSet) {
	pf.StringVar(&t.CertFile, prefix+"tls-cert-file", "", "TLS certificate file")
	pf.StringVar(&t.KeyFile, prefix+"tls-key-file", "", "TLS key file")
}

func (t *TelemetryConfig) BindFlags(prefix string, pf *pflag.FlagSet) {
	pf.BoolVar(&t.Enabled, prefix+"telemetry-enabled", t.Enabled, "Whether to enable telemetry")
	pf.StringVar(&t.Path, prefix+"telemetry-path", t.Path, "Telemetry path")
}

func (c *CorsConfig) BindFlags(prefix string, pf *pflag.FlagSet) {
	pf.IntVar(&c.MaxAge, prefix+"cors-max-age", c.MaxAge, "CORS MaxAge value")
	pf.StringSliceVar(&c.AllowedOrigins, prefix+"cors-allowed-origin", c.AllowedOrigins, "CORS allowed origin")
}

func (s *ServerConfig) BindFlags(prefix string, pf *pflag.FlagSet) {
	pf.StringVar(&s.ListenAddress, prefix+"listen-address", s.ListenAddress, "Address to listen on")
	pf.StringVar(&s.APIPrefix, prefix+"api-prefix", s.APIPrefix, "API prefix")
	pf.DurationVar(s.ReadTimeout, prefix+"read-timeout", 30*time.Second, "Maximum duration for reading the entire request")
	pf.DurationVar(s.ReadHeaderTimeout, prefix+"read-header-timeout", 30*time.Second, "Amount of time allowed to read request headers")
	pf.DurationVar(s.WriteTimeout, prefix+"write-timeout", 30*time.Second, "Maximum duration before timing out writes of the response")
	pf.DurationVar(s.IdleTimeout, prefix+"idle-timeout", 30*time.Second, "Maximum amount of time to wait for the next request when keep-alives are enabled")
}

// Check checks if configuration is semantically valid
func (s *ServerConfig) Check() error {
	if s.Cors != nil {
		if s.Cors.MaxAge < 0 {
			return ErrCorsBadMaxAge
		}
	}
	if s.Telemetry != nil {
		if len(s.Telemetry.Path) == 0 {
			s.Telemetry.Path = DefaultMetricPath
		}
	}
	if s.ListenAddress == "" {
		return ErrListenAddressMissing
	}
	return nil
}

func (s *ServerConfig) isTls() bool {
	if s.TLS == nil {
		return false
	}
	return len(s.TLS.CertFile) > 0 && len(s.TLS.KeyFile) > 0
}

func (s *ServerConfig) RunUntil(srv *http.Server, stopCh <-chan struct{}) error {
	var (
		err error
		l   net.Listener
	)
	shTimeout := time.Second * 10
	if s.ReadHeaderTimeout != nil {
		srv.ReadHeaderTimeout = *s.ReadHeaderTimeout
	}
	if s.ReadTimeout != nil {
		srv.ReadTimeout = *s.ReadTimeout
	}
	if s.IdleTimeout != nil {
		srv.IdleTimeout = *s.IdleTimeout
	}
	if s.WriteTimeout != nil {
		srv.WriteTimeout = *s.WriteTimeout
	}
	if s.ShutdownTimeout != nil {
		shTimeout = *s.ShutdownTimeout
	}
	if l, err = net.Listen("tcp", s.ListenAddress); err != nil {
		return err
	}

	errCh := make(chan error, 1)
	go func() {
		if s.isTls() {
			errCh <- srv.ServeTLS(l, s.TLS.CertFile, s.TLS.KeyFile)
		} else {
			errCh <- srv.Serve(l)
		}
	}()

	select {
	case err = <-errCh:
		return err
	case <-stopCh:
	}

	ctx, cancel := context.WithTimeout(context.Background(), shTimeout)
	defer cancel()

	if err = srv.Shutdown(ctx); err != nil {
		_ = srv.Close()
		return err
	}

	if err = <-errCh; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (s *ServerConfig) RunForever(srv *http.Server) error {
	return s.RunUntil(srv, make(chan struct{}))
}
