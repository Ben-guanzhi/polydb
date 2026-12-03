package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// genprotocol：polydb 协议防漂移工具。
//
//	ts   —— 从 spec/ 生成 web/src/api/index.ts（--check 仅校验不写回）
//	check —— spec ↔ Rust ↔ Go wire 形态比对，漂移即非零退出
//	docs  —— 文档里反引号标出的 POLYDB_* 标识符必须存在于源码，防文档漂移
func main() {
	repo := repoRoot()
	if repo == "" {
		fatal("cannot locate project root (spec/schemas/common.json not found above cwd)")
	}
	// specDir 默认指向契约根：过渡期用产品仓内 spec/（契约根 = spec/），设置
	// POLYDB_SPEC_ROOT 后指向任意契约根（如 workspace-spec/migrated，其本身含 schemas/）。
	defaultSpec := specRoot()
	specDir := flag.String("spec", defaultSpec, "spec directory (contract root; default from POLYDB_SPEC_ROOT or repo/spec)")
	rustDir := flag.String("rust", filepath.Join(repo, "rust", "crates", "protocol", "src"), "rust protocol src dir")
	goDir := flag.String("go", filepath.Join(repo, "go", "pkg", "protocol"), "go protocol dir")
	tsFile := flag.String("ts", filepath.Join(repo, "web", "src", "api", "index.ts"), "TS output file")
	flag.Parse()

	var cmd string
	var rest []string
	if args := flag.Args(); len(args) > 0 {
		cmd, rest = args[0], args[1:]
	}
	check := false
	for _, a := range rest {
		if a == "--check" {
			check = true
		}
	}
	switch cmd {
	case "ts":
		runTS(specDir, tsFile, rest...)
	case "check":
		runCheck(repo, *specDir, *rustDir, *goDir)
	case "dispatch":
		runDispatch(repo)
	case "ops":
		runOps(repo, *specDir, check)
	case "docs":
		runDocs(repo)
	default:
		fmt.Fprintln(os.Stderr, "usage: genprotocol ts [--check] | genprotocol check | genprotocol dispatch | genprotocol ops [--check] | genprotocol docs")
		os.Exit(2)
	}
}

// productRoot 定位 polydb 产品仓根（含 spec/rust/go/web 产物目录）。
//
// 从当前目录向上查找含 spec/schemas/common.json 的目录；若找不到本地 spec
// （如拆仓后的独立产品仓，没有 spec/），退而查找含 tools/genprotocol 的目录
// 作为产品根——这样从 tools/genprotocol 运行时，上调两级即得到仓根，
// 不会错误地一路走到文件系统根目录。
func productRoot() string {
	dir, _ := os.Getwd()
	start := dir
	for {
		if _, err := os.Stat(filepath.Join(dir, "spec", "schemas", "common.json")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	// 无本地 spec：从起点向上找含 tools/genprotocol 的目录作为产品根。
	dir = start
	for {
		if _, err := os.Stat(filepath.Join(dir, "tools", "genprotocol", "main.go")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return start
}

// specRoot 定位契约根目录（含 schemas/common.json），用于四门禁加载契约。
//
// shim 已删除：依次尝试 POLYDB_SPEC_ROOT、仓内 vendored contracts/spec、
// 兄弟仓 workspace-spec/migrated，最后回退历史 spec/ 以保留诊断信息。
// 本地与 CI 默认均应命中仓内 vendored 契约，不再依赖已删除的 polydb/spec。
func specRoot() string {
	if env := os.Getenv("POLYDB_SPEC_ROOT"); env != "" {
		if _, err := os.Stat(filepath.Join(env, "schemas", "common.json")); err == nil {
			return env
		}
	}
	root := productRoot()
	for _, candidate := range []string{
		filepath.Join(root, "contracts", "spec"),
		filepath.Join(root, "..", "workspace-spec", "migrated"),
	} {
		if _, err := os.Stat(filepath.Join(candidate, "schemas", "common.json")); err == nil {
			return candidate
		}
	}
	return filepath.Join(root, "spec")
}

// repoRoot 返回产品仓根（用于定位 rust/go/ts 产物目录）。
func repoRoot() string {
	return productRoot()
}

func loadSpecModel(specDir string) *Spec {
	spec, err := LoadSpec(specDir)
	if err != nil {
		fatal("load spec: %v", err)
	}
	return spec
}

func runTS(specDirPtr, tsFile *string, args ...string) {
	check := false
	for _, a := range args {
		if a == "--check" {
			check = true
		}
	}
	spec := loadSpecModel(*specDirPtr)
	out := GenTS(spec)
	if check {
		cur, err := os.ReadFile(*tsFile)
		if err != nil {
			fatal("read %s: %v", *tsFile, err)
		}
		if string(cur) != out {
			fmt.Fprintf(os.Stderr, "web/src/api/index.ts is stale — run `go run polydb.dev/tools/genprotocol ts` after spec changes\n")
			os.Exit(1)
		}
		fmt.Println("TS types up to date")
		return
	}
	if err := os.MkdirAll(filepath.Dir(*tsFile), 0o755); err != nil {
		fatal(err.Error())
	}
	if err := os.WriteFile(*tsFile, []byte(out), 0o644); err != nil {
		fatal("write %s: %v", *tsFile, err)
	}
	fmt.Printf("generated %s\n", *tsFile)
}

func runCheck(repo, specDir, rustDir, goDir string) {
	spec := loadSpecModel(specDir)
	rust, err := ParseRustDir(rustDir)
	if err != nil {
		fatal("parse rust: %v", err)
	}
	gos, err := ParseGoDir(goDir)
	if err != nil {
		fatal("parse go: %v", err)
	}
	var allErrs []string
	allErrs = append(allErrs, CheckSide(spec, rust, "rust")...)
	allErrs = append(allErrs, CheckSide(spec, gos, "go")...)
	// PD-15：分派层门禁并入 check，使四门禁之一即可机械发现驱动注册漂移。
	allErrs = append(allErrs, CheckDispatch(repo)...)
	for _, w := range rust.Warns {
		allErrs = append(allErrs, "[rust] warn: "+w)
	}
	if len(allErrs) > 0 {
		fmt.Fprintf(os.Stderr, "protocol drift detected (%d):\n\n%s\n", len(allErrs), strings.Join(allErrs, "\n"))
		os.Exit(1)
	}
	fmt.Printf("protocol check OK: %d spec types vs rust + go (+ dispatch: Go registry + Rust open_driver)\n", len(spec.Order))
}

// runDispatch 是 check 内 dispatch 子集的独立入口（`genprotocol dispatch`）。
func runDispatch(repo string) {
	errs := CheckDispatch(repo)
	if len(errs) > 0 {
		fmt.Fprintf(os.Stderr, "driver dispatch drift detected (%d):\n\n%s\n", len(errs), strings.Join(errs, "\n"))
		os.Exit(1)
	}
	fmt.Println("driver dispatch check OK: spec kinds == Go protocol kinds == registered openers, no hand-written switch")
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "genprotocol: "+format+"\n", args...)
	os.Exit(1)
}
