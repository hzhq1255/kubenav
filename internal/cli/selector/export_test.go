package selector

// 外部集成测试通过命令入口准备真实目录，再用模拟屏幕驱动选择器。
var (
	ChooseForTest          = choose
	ChooseNamespaceForTest = chooseNamespace
)
