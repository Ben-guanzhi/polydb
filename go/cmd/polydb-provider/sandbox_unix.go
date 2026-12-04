//go:build !windows

package main

import (
	"fmt"
	"os"
	"strconv"
	"syscall"
	"time"
)

// selfLimitMemory 自限地址空间（RLIMIT_AS，§16.16.2 Unix 行）。
// 宿主通过 POLYDB_PROVIDER_MEM_MB 下发上限；provider 自己应用——这是 Unix 上
// 「fork 时替子进程设 rlimit」不可用时的最小可行形态。
func selfLimitMemory() {
	mb := os.Getenv("POLYDB_PROVIDER_MEM_MB")
	if mb == "" {
		mb = "512"
	}
	n, err := strconv.Atoi(mb)
	if err != nil || n <= 0 {
		return
	}
	limit := syscall.Rlimit{Cur: uint64(n) << 20, Max: uint64(n) << 20}
	if err := syscall.Setrlimit(syscall.RLIMIT_AS, &limit); err != nil {
		// 自限失败不阻断启动（沙箱尽力而为，§16.16.3）。
		fmt.Fprintln(os.Stderr, "polydb-provider: setrlimit:", err)
	}
}

// watchParentPID 自检父进程（§16.16.1 Unix 行）：宿主死亡后本进程被 init
// 收养（getppid 变化）→ 自行退出。轮询 2s 一次，足够及时且开销可忽略。
//
// 只在「父进程确实是宿主的直接子进程」时才可判定：若进程被中间层（shell、
// CI 的 gate.sh 包装、go test 的子进程调度）拉起，getppid() 一开始就不等于
// 期望值，但这不是「宿主已死」——直接退出会让 provider 在宿主刚 spawn 它时
// 立刻死掉（CI 上表现为 provider process exited）。因此这里把「起始值不同」
// 当作无法自检（放行），只对「起始值相同、之后变了」判定宿主死亡。
func watchParentPID(parentPID string) {
	want, err := strconv.Atoi(parentPID)
	if err != nil {
		return
	}
	initial := os.Getppid()
	if initial != want {
		// 已被中间层重新父化，无从判定宿主存活：不自杀，交给 stdio EOF 收尾。
		return
	}
	for {
		time.Sleep(2 * time.Second)
		if os.Getppid() != want {
			fmt.Fprintln(os.Stderr, "polydb-provider: host exited, exiting")
			os.Exit(0)
		}
	}
}
