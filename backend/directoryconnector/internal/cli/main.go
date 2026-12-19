package cli

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/ambi/idmagic/backend/directoryconnector/internal/api_http"
	"github.com/ambi/idmagic/backend/directoryconnector/internal/ldap_goldap"
	directoryconnectorports "github.com/ambi/idmagic/backend/directoryconnector/internal/ports"
	"github.com/ambi/idmagic/backend/directoryconnector/internal/state_file"
	directoryconnectorusecases "github.com/ambi/idmagic/backend/directoryconnector/internal/usecases"
)

const usage = `usage:
  idmagic-directory-connector check -config <file>    read ldap and report what a full sync would send, sending nothing
  idmagic-directory-connector enroll -config <file>   read the enrollment token from stdin and enroll
  idmagic-directory-connector run -config <file> [-once]
`

// Main はサブコマンドを実行し、終了コードを返す。ctx が終わると常駐の同期を止める。
func Main(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = io.WriteString(stderr, usage)
		return 2
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "path to the connector configuration file")
	once := flags.Bool("once", false, "sync once and exit (run only)")
	if err := flags.Parse(args[1:]); err != nil || *configPath == "" || (args[0] != "run" && *once) {
		_, _ = io.WriteString(stderr, usage)
		return 2
	}
	config, err := LoadConfig(*configPath)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "invalid configuration: %v\n", err)
		return 2
	}
	transport := &http.Transport{TLSClientConfig: config.IdMagicTLS}
	if config.Proxy != nil {
		transport.Proxy = http.ProxyURL(config.Proxy)
	}
	httpClient := &http.Client{Timeout: time.Minute, Transport: transport}
	switch args[0] {
	case "check":
		return check(ctx, config, stdout, stderr)
	case "enroll":
		return enroll(ctx, config, httpClient, stdin, stdout, stderr)
	case "run":
		return run(ctx, config, httpClient, *once, stderr)
	default:
		_, _ = io.WriteString(stderr, usage)
		return 2
	}
}

// check は IdMagic へ接続せずに検索の範囲を読み、送るはずの項目の数と送らないエントリを出す
// (REQ-DIRECTORYCONNECTOR-006)。
func check(ctx context.Context, config Config, stdout, stderr io.Writer) int {
	directory, err := ldap_goldap.New(config.LDAP)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "check: %v\n", err)
		return 2
	}
	result, err := directoryconnectorusecases.Check(ctx, directory, config.Dialect, config.Scope, config.Mapping, config.GroupMapping)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "check: %v\n", err)
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "%d users and %d groups would be sent, %d entries would be skipped\n", result.Items, result.Groups, len(result.Skipped))
	for _, skipped := range result.Skipped {
		_, _ = fmt.Fprintf(stdout, "skipped %s: missing %s\n", skipped.DN, skipped.Attribute)
	}
	return 0
}

func enroll(ctx context.Context, config Config, httpClient *http.Client, stdin io.Reader, stdout, stderr io.Writer) int {
	line, err := bufio.NewReader(stdin).ReadString('\n')
	token := strings.TrimSpace(line)
	if token == "" || (err != nil && !errors.Is(err, io.EOF)) {
		_, _ = io.WriteString(stderr, "enroll: no enrollment token on stdin\n")
		return 2
	}
	enrollment, err := directoryconnectorusecases.Enroll(ctx, api_http.NewEnrollmentClient(config.RealmURL, httpClient), state_file.New(config.StateDir), token)
	if err != nil {
		if api, ok := errors.AsType[*directoryconnectorports.APIError](err); ok {
			_, _ = fmt.Fprintf(stderr, "enroll: refused with status %d %s\n", api.Status, api.Type)
		} else {
			_, _ = fmt.Fprintf(stderr, "enroll: %v\n", err)
		}
		return 1
	}
	_, _ = fmt.Fprintf(stdout, "enrolled connector %s with key %s\n", enrollment.ConnectorID, enrollment.KeyID)
	return 0
}

func run(ctx context.Context, config Config, httpClient *http.Client, once bool, stderr io.Writer) int {
	log := slog.New(slog.NewJSONHandler(stderr, nil))
	if once && config.AuthenticationOnly {
		log.Error("authentication-only connector requires continuous mode")
		return 2
	}
	store := state_file.New(config.StateDir)
	key, enrollment, err := store.LoadCredentials()
	if err != nil {
		log.Error("cannot start", "error", err.Error())
		return 1
	}
	directory, err := ldap_goldap.New(config.LDAP)
	if err != nil {
		log.Error("cannot start", "error", err.Error())
		return 2
	}
	syncer := directoryconnectorusecases.Syncer{
		Directory: directory, API: api_http.NewClient(config.RealmURL, httpClient, key, enrollment, time.Now), Cursors: store,
		Dialect: config.Dialect, Scope: config.Scope, Mapping: config.Mapping,
		GroupMapping: config.GroupMapping, FullInterval: config.FullInterval,
		Now: time.Now, Sleep: sleep, Log: log,
	}
	if !once {
		encryptionKey, err := store.LoadEncryptionKey(enrollment.KeyID)
		if err != nil {
			log.Error("cannot load encryption key")
			return 1
		}
		receiver := directoryconnectorusecases.PasswordReceiver{API: api_http.NewClient(config.RealmURL, httpClient, key, enrollment, time.Now), Directory: directory, Key: encryptionKey, ConnectorID: enrollment.ConnectorID, Scope: config.Scope, Mapping: config.Mapping.Attributes, Now: time.Now, Sleep: sleep}
		if config.AuthenticationOnly {
			receiver.Run(ctx)
			return 0
		}
		receiveCtx, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() { defer close(done); receiver.Run(receiveCtx) }()
		syncer.Run(ctx, config.Interval)
		cancel()
		<-done
		return 0
	}
	if _, err := syncer.SyncOnce(ctx); err != nil {
		log.Error("sync failed", "error", err.Error())
		return 1
	}
	return 0
}

func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
