package selector

import (
	"fmt"
	"testing"

	"github.com/hzhq1255/kubenav/internal/common/i18n"
	"github.com/hzhq1255/kubenav/internal/environment"
)

// 交替改变宽度，测量完整排版，避免只测到同宽缓存。
func BenchmarkSelectorLayout(b *testing.B) {
	for _, n := range []int{1000, 5000} {
		for _, prefix := range []string{"production-infrastructure-shared-region-zone-", "华东生产环境基础设施共享区域支付服务集群编号-"} {
			b.Run(fmt.Sprintf("%d/%s", n, prefix), func(b *testing.B) {
				v := selectorView{lang: i18n.English, rows: make([]environment.Item, n)}
				for i := range v.rows {
					r := &v.rows[i]
					r.ID = fmt.Sprintf("%032d", i)
					r.Name = fmt.Sprintf("%s%04d", prefix, i)
					r.Context, r.Namespace = r.Name, "default"
					r.Server, r.User = "https://127.0.0.1:6443", "operator"
				}
				v.filter("")
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					v.layout(108 + i%2)
				}
			})
		}
	}
}
