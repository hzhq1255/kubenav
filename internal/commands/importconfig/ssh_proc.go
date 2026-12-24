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
				continue
			}
			if err != nil {
				return false, err
			}
			// comm 可能含空格和右括号。只取最后一个右括号后的状态字段。
			i := bytes.LastIndexByte(stat, ')')
			if i < 0 || len(stat) <= i+3 || stat[i+1] != ' ' || stat[i+3] != ' ' {
				return false, syscall.EINVAL
			}
			if stat[i+2] != 'Z' && stat[i+2] != 'X' {
				return false, nil
			}
			found = true
		}
	}
}
