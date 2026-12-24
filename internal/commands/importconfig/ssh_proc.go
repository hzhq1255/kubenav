package importconfig

import (
	"bytes"
	"io"
	"os"
	"strconv"
	"syscall"
	"time"
)

// Linux 仅在回收组长后仍有组成员时调用。按批读取数字目录名，只有本组
// 成员才读取 stat。未找到成员时交给下一次组存在性检查，避免把不可见当作退出。
func sshProcGroupEmpty(root string, group int, getpgid func(int) (int, error), deadline time.Time) (bool, error) {
	dir, err := os.Open(root)
	if err != nil {
		return false, err
	}
	defer dir.Close()
	found := false
	for {
		names, err := dir.Readdirnames(128)
		if err == io.EOF {
			return found, nil
		}
		if err != nil {
			return false, err
		}
		for _, name := range names {
			if !time.Now().Before(deadline) {
				return false, os.ErrDeadlineExceeded
			}
			pid, err := strconv.Atoi(name)
			if err != nil || pid <= 0 {
				continue
			}
			pgid, err := getpgid(pid)
			if err == syscall.ESRCH {
				continue
			}
			if err != nil {
				return false, err
			}
			if pgid != group {
				continue
			}
			stat, err := os.ReadFile(root + "/" + name + "/stat")
			if os.IsNotExist(err) {
				// 刚确认过本组归属，下一轮重新确认组是否消失。
				return false, nil
			}
			if err != nil {
				return false, err
			}
			// comm 可能含空格和右括号。最后一个右括号后从第 3 项 state 开始。
			i := bytes.LastIndexByte(stat, ')')
			if i < 0 || i+1 >= len(stat) || stat[i+1] != ' ' {
				return false, syscall.EINVAL
			}
			const numThreads = 20 - 3
			fields := bytes.SplitN(bytes.TrimSuffix(stat[i+2:], []byte("\n")), []byte(" "), numThreads+2)
			if len(fields) <= numThreads || len(fields[0]) != 1 {
				return false, syscall.EINVAL
			}
			threads, err := strconv.ParseUint(string(fields[numThreads]), 10, 32)
			if err != nil || threads == 0 {
				return false, syscall.EINVAL
			}
			// 主线程退出后其他线程仍可能持有终端。
			state := fields[0][0]
			if threads != 1 || (state != 'Z' && state != 'X') {
				return false, nil
			}
			found = true
		}
	}
}
