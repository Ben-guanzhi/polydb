package contract

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/polydb/polydb/pkg/appcore"
	"github.com/polydb/polydb/pkg/keyring"
	"github.com/polydb/polydb/pkg/server"
	"github.com/polydb/polydb/pkg/storage"
)

// Backend 表示一个被测试的服务端实现。
type Backend struct {
	name string
	base string
	// hub 仅 Go 后端非 nil（进程内 server 的 ProviderHub）：测试观测 hub 层
	// 状态用（如 §16.19 配置对账的撤下证据）。Rust 后端为 nil。
	// 端点模式（跨仓）下也为 nil——远程实例的进程内状态不可观测。
	hub *server.ProviderHub
	// remote 标记该后端由外部端点注入（跨仓模式），不是本测试进程启动的。
	// 用于：① 清理时不误杀外部进程；② hub 级白盒断言据此 skip 并登记不可比项。
	remote bool
}

// externalEndpoints 返回跨仓模式的端点（POLYDB_GO_BASE / POLYDB_RUST_BASE）。
//
// 契约测试跨仓改造（2026-12-02）：拆分后 polydb-server 仓只有 Go server、
// polydb-gui 聚合根仓有 Rust server，两端不再在同一 checkout。设置这两个
// 环境变量后，测试通过纯 HTTP 连已部署实例（client.go 本就是纯 HTTP 客户端，
// 断言层零改动）；不设置则走原「本地构建双后端」模式，保留同仓白盒对拍。
func externalEndpoints() (goBase, rustBase string) {
	return os.Getenv("POLYDB_GO_BASE"), os.Getenv("POLYDB_RUST_BASE")
}

// dialExternalBackend 校验外部端点可达。这是「纪律红线」：端点一旦配置，
// 拨号失败必须 t.Fatalf —— 绝不能像本地 Rust 那样记 skip，否则会出现
// 「两个端点都没连上、0 后端、全部测试假绿」。
func dialExternalBackend(t *testing.T, name, base string) *Backend {
	t.Helper()
	if base == "" {
		t.Fatalf("%s endpoint configured but empty", name)
	}
	if err := waitForHealth(base, 10*time.Second); err != nil {
		t.Fatalf("%s endpoint %s unreachable: %v (external endpoints must be live; configure POLYDB_GO_BASE / POLYDB_RUST_BASE correctly)", name, base, err)
	}
	return &Backend{name: name, base: base, remote: true}
}

// backends 提供全部可用后端：Go 进程内 + Rust 二进制（若已构建）。
func backends(t *testing.T) []*Backend {
	t.Helper()
	return backendsWithToken(t, "")
}

// backendsWithPolicy 启动带 provider attach 白名单的后端（allow 为 key 列表；
// nil = 不授权任何 key，attach 一律被拒）。
func backendsWithPolicy(t *testing.T, token string, allow []string) []*Backend {
	t.Helper()
	return backendsWithProviderProcs(t, token, allow, nil)
}

// backendsWithProviderProcs 启动带 attach 白名单与 provider 进程配置的后端。
//
// providerProcs 是原始 `key=命令` 对的列表（behavior.md §16.13.1）：宿主按
// 配置拉起 provider 进程，客户端不能指定命令。**同 key 可出现多条**——
// commutative key（§16.18）的多实例即由此配置。nil = 不配置任何进程。
func backendsWithProviderProcs(t *testing.T, token string, allow []string, providerProcs []string) []*Backend {
	t.Helper()
	out := []*Backend{startGoBackendWithPolicy(t, token, allow, providerProcs)}
	if b, err := startRustBackendWithPolicy(t, token, allow, providerProcs); err != nil {
		t.Logf("rust backend skipped: %v", err)
	} else {
		out = append(out, b)
	}
	return out
}

// backendWithProviderConfigFile 启动双后端，配置完全由**配置文件**驱动
// （§16.19）：POLYDB_PROVIDER_CONFIG_FILE + 短轮询周期。白名单/进程表经
// 文件对账增量生效。
func backendWithProviderConfigFile(t *testing.T, cfgPath string) []*Backend {
	t.Helper()
	out := []*Backend{startGoBackendWithConfigFile(t, cfgPath)}
	if b, err := startRustBackendWithConfigFile(t, cfgPath); err != nil {
		t.Logf("rust backend skipped: %v", err)
	} else {
		out = append(out, b)
	}
	return out
}

func startGoBackendWithConfigFile(t *testing.T, cfgPath string) *Backend {
	t.Helper()
	db, err := storage.Open(filepath.Join(t.TempDir(), "polydb.db"))
	if err != nil {
		t.Fatalf("open storage: %v", err)
	}
	kr, err := keyring.NewFileKeyring(t.TempDir(), "contract-test")
	if err != nil {
		t.Fatalf("open keyring: %v", err)
	}
	// §16.19：配置对账的源头是文件（在 server 构造前生效——New 时启动 watcher）。
	// 初始白名单为空：由文件首次读取覆盖。
	t.Setenv("POLYDB_PROVIDER_CONFIG_FILE", cfgPath)
	t.Setenv("POLYDB_PROVIDER_CONFIG_POLL_MS", "200")
	// provider 按 §16.16.2 自限 RLIMIT_AS（默认 512 MiB）。Go 运行时在 Linux
	// 上预留的虚拟地址空间足以把初始化逼到 mmap 失败，进程无 hello 直接死掉，
	// 表现为 "provider process ... never became ready"。契约测试验证的是
	// provider 协议与对账行为，不是沙箱上限本身，故放宽到不会误伤运行时的值。
	t.Setenv("POLYDB_PROVIDER_MEM_MB", "4096")
	srv := server.NewWithToken(appcore.New(db, kr), "")
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() {
		srv.Close()
		ts.Close()
		db.Close()
	})
	return &Backend{name: "go", base: ts.URL, hub: srv.Hub()}
}

func startRustBackendWithConfigFile(t *testing.T, cfgPath string) (*Backend, error) {
	t.Helper()
	bin := rustBinary()
	if _, err := os.Stat(bin); err != nil {
		return nil, fmt.Errorf("rust server binary not found at %s", bin)
	}
	addr := freeAddr(t)
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(),
		"POLYDB_ADDR="+addr,
		"POLYDB_DATA_DIR="+t.TempDir(),
		"POLYDB_PROVIDER_CONFIG_FILE="+cfgPath,
		"POLYDB_PROVIDER_CONFIG_POLL_MS=200",
		// 同 startGoBackendWithConfigFile：避免 §16.16.2 的默认 512 MiB
		// RLIMIT_AS 在 CI 上把 provider 逼死在初始化阶段。
		"POLYDB_PROVIDER_MEM_MB=4096",
	)
	var out strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &out
	// 诊断用：POLYDB_CONTRACT_VERBOSE=1 时透传后端日志（与
	// startRustBackendWithPolicy 的机制一致）。
	if os.Getenv("POLYDB_CONTRACT_VERBOSE") != "" {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	}
	// 记录 stderr 尾部供诊断（diag_config_test 打印）。
	rustServerStderrTail = func() string {
		s := out.String()
		if len(s) > 2000 {
			return s[len(s)-2000:]
		}
		return s
	}
	_ = rustServerStderrTail
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	base := "http://" + addr
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	if err := waitForHealth(base, 15*time.Second); err != nil {
		return nil, err
	}
	return &Backend{name: "rust", base: base}, nil
}

// rustServerStderrTail 是诊断辅助：最近一次启动的 Rust 后端 stderr 尾部
// （diag_config_test 打印；非诊断路径不读）。
var rustServerStderrTail = func() string { return "" }

func startGoBackend(t *testing.T, token string) *Backend {
	t.Helper()
	return startGoBackendWithPolicy(t, token, nil, nil)
}

func startGoBackendWithPolicy(t *testing.T, token string, allow []string, providerProcs []string) *Backend {
	t.Helper()
	db, err := storage.Open(filepath.Join(t.TempDir(), "polydb.db"))
	if err != nil {
		t.Fatalf("open storage: %v", err)
	}
	kr, err := keyring.NewFileKeyring(t.TempDir(), "contract-test")
	if err != nil {
		t.Fatalf("open keyring: %v", err)
	}
	// provider 进程与 attach 白名单都在 server 构造前生效（New 读它们，
	// §16.10.1 / §16.13.1）。用 t.Setenv 而非注入：进程端点注册在构造时
	// 创建的 hub 上，事后替换 hub 会丢掉它们。
	t.Setenv("POLYDB_PROVIDER_ALLOW", strings.Join(allow, ","))
	if len(providerProcs) > 0 {
		t.Setenv("POLYDB_PROVIDER_PROCS", strings.Join(providerProcs, ","))
	}
	// 同 startGoBackendWithConfigFile：避免 §16.16.2 的默认 512 MiB
	// RLIMIT_AS 在 CI 上把 provider 逼死在初始化阶段。
	t.Setenv("POLYDB_PROVIDER_MEM_MB", "4096")
	srv := server.NewWithToken(appcore.New(db, kr), token)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() {
		// Close 终止并回收 provider 进程（§16.13.4：不留僵尸、不锁住
		// provider 二进制文件——否则临时目录清理会失败）。
		srv.Close()
		ts.Close()
		db.Close()
	})
	return &Backend{name: "go", base: ts.URL}
}

// （多实例：同 key 可出现多条，§16.18——直接 strings.Join 原始 pair。）

// backendsWithToken 同 backends，但服务端以指定 token 启用 Bearer 鉴权（behavior.md §12.1）。
//
// 跨仓（端点）模式：POLYDB_GO_BASE / POLYDB_RUST_BASE 任一非空即进入——
// 只连配置的端点并严格校验可达（不可达即 fatal，不 skip），不再本地构建后端。
// 注意带 policy/provider 配置的场景（backendsWithPolicy 等）仍需本地模式，
// 因为这些能力依赖进程内 hub 观测，见各函数内的端点分支说明。
func backendsWithToken(t *testing.T, token string) []*Backend {
	t.Helper()
	goBase, rustBase := externalEndpoints()
	if goBase != "" || rustBase != "" {
		return externalBackends(t, goBase, rustBase)
	}
	out := []*Backend{startGoBackend(t, token)}
	if b, err := startRustBackend(t, token); err != nil {
		t.Logf("rust backend skipped: %v", err)
	} else {
		out = append(out, b)
	}
	return out
}

// externalBackends 组装跨仓端点列表。两个端点都为空是调用方错误（fatal）；
// 只配了一个时只测那一个（另一端不 skip 成"通过"，而是清晰地不纳入列表，
// 并在日志里说明——避免 silent 假绿）。
func externalBackends(t *testing.T, goBase, rustBase string) []*Backend {
	t.Helper()
	if goBase == "" && rustBase == "" {
		t.Fatal("cross-repo mode requested but neither POLYDB_GO_BASE nor POLYDB_RUST_BASE is set")
	}
	var out []*Backend
	if goBase != "" {
		out = append(out, dialExternalBackend(t, "go", goBase))
	} else {
		t.Logf("POLYDB_GO_BASE unset; go backend not included in this run")
	}
	if rustBase != "" {
		out = append(out, dialExternalBackend(t, "rust", rustBase))
	} else {
		t.Logf("POLYDB_RUST_BASE unset; rust backend not included in this run")
	}
	return out
}

func startRustBackend(t *testing.T, token string) (*Backend, error) {
	t.Helper()
	return startRustBackendWithPolicy(t, token, nil, nil)
}

// startRustBackendWithPolicy 启动带 provider attach 白名单与 provider 进程配置的
// Rust 后端。白名单经 POLYDB_PROVIDER_ALLOW 传入，进程配置经
// POLYDB_PROVIDER_PROCS 传入（deny-by-default）。
func startRustBackendWithPolicy(t *testing.T, token string, allow []string, providerProcs []string) (*Backend, error) {
	t.Helper()
	bin := rustBinary()
	if _, err := os.Stat(bin); err != nil {
		return nil, fmt.Errorf("rust server binary not found at %s (build with: cd rust && cargo build -p polydb-server)", bin)
	}
	addr := freeAddr(t)
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(),
		"POLYDB_ADDR="+addr,
		"POLYDB_DATA_DIR="+t.TempDir(),
		"POLYDB_PROVIDER_ALLOW="+strings.Join(allow, ","),
		"POLYDB_PROVIDER_PROCS="+strings.Join(providerProcs, ","),
		// 同 startGoBackendWithConfigFile：避免 §16.16.2 的默认 512 MiB
		// RLIMIT_AS 在 CI 上把 provider 逼死在初始化阶段。
		"POLYDB_PROVIDER_MEM_MB=4096",
	)
	if token != "" {
		cmd.Env = append(cmd.Env, "POLYDB_SERVER_TOKEN="+token)
	}
	var out strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &out
	// 诊断用：POLYDB_CONTRACT_VERBOSE=1 时把后端日志透传到测试输出
	//（Rust server 的 tracing 与 provider 进程的问题都体现在这里）。
	if os.Getenv("POLYDB_CONTRACT_VERBOSE") != "" {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start rust server: %v", err)
	}
	t.Cleanup(func() {
		cmd.Process.Kill()
		cmd.Wait()
	})
	base := "http://" + addr
	// 30s 窗口：Rust debug 构建的 axum server 在 Windows 上首次启动可能 >10s
	// （tokio 冷启动 + axum 路由表初始化），给足余量避免 CI 上 flaky。
	if err := waitForHealth(base, 30*time.Second); err != nil {
		state := ""
		if cmd.ProcessState != nil {
			state = cmd.ProcessState.String()
		}
		return nil, fmt.Errorf("rust server not ready: %v; proc=%s pid=%d bin=%s addr=%s; logs:\n%s",
			err, state, cmd.Process.Pid, bin, addr, out.String())
	}
	return &Backend{name: "rust", base: base}, nil
}

func rustBinary() string {
	if b := os.Getenv("POLYDB_RUST_BIN"); b != "" {
		return b
	}
	exe := "polydb-server"
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	return filepath.Join("..", "..", "rust", "target", "debug", exe)
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("free port: %v", err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

func waitForHealth(base string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		resp, err := http.Get(base + "/api/health")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("health check timed out")
}
