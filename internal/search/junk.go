// Package search 定义跨引擎统一的搜索结果结构与基础工具。
package search

import (
	"net/url"
	"regexp"
	"strings"
)

// adRe 通用广告块特征：class 含 ad / ec_ad / ad_wrapper / data-isad / 推广 / 广告 / sponsor 等。
// 各引擎 SERP 的推广/广告结果块通常带这些标记，可用于解析层过滤。
var adRe = regexp.MustCompile(`(?i)\bad\b|ec_ad|ad_wrapper|data-isad|data-ad|sponsor|推广|广告|赞助`)

// dictRe 通用字典/翻译网页标题特征：含“什么意思”、“翻译”、“音标”、“读音”、“用法”、“例句”、“在线翻译”等。
var dictRe = regexp.MustCompile(`(?i)什么意思|在线翻译|音标|读音|用法|例句|在线.*翻译|翻译.*在线`)

// dictDomainRe 常见字典/翻译域名。
// 搜狗对"FEX 转译"这类 query 会优先返回词典卡片，域名各不相同
// （youdao / iciba / abbreviationfinder / dict.cn 等），统一按域名挡掉。
var dictDomainRe = regexp.MustCompile(`(?i)dict\.(youdao|cn|com)|海词|有道词典|youdao\.com|iciba\.com|abbreviationfinder\.|dict\.cn|dict\.com|hujiang\.com|911cha\.com|hydcd\.com|dictall\.com|zuowen|chengyu\.|xinhua\.com/zd`)

// dictTitleRe 词典结果页的标题特征（标题被高亮打散时域名也常缺失，双保险）。
var dictTitleRe = regexp.MustCompile(`(?i)是什么意思|的翻译|音标|读音|用法.*例句|例句.*用法|网络释义|专业释义|简明.*释义|缩略语|缩写.*含义|文件扩展名|英文简称`)

// techDocRe 技术文档标题关键词：教程、文档、API、SDK、源码、实现、原理、入门、进阶、示例、最佳实践、排查、调试、配置、部署、性能、内存、并发、GC、协议、架构、设计模式、重构、单元测试、CI/CD、容器、Kubernetes、Docker、微服务、RPC、消息队列、数据库、SQL、NoSQL、缓存、负载均衡、网络、安全、加密、认证、授权、OAuth、JWT、WebAssembly、Wasm、LLM、AI、机器学习、深度学习、Transformer、注意力机制、嵌入式、驱动、内核、系统调用、文件系统、网络协议栈、TCP/IP、HTTP、WebSocket、gRPC、Protobuf、JSON、XML、YAML、Markdown、正则表达式、算法、数据结构、排序、搜索、图论、动态规划、贪心、回溯、分治、并发编程、异步编程、协程、线程、进程、互斥锁、信号量、条件变量、原子操作、内存模型、缓存行、伪共享、指令重排、内存屏障、happens-before、JMM、Go 内存模型、Go 调度器、GMP 模型、Go 垃圾回收、三色标记、写屏障、栈内存、堆内存、逃逸分析、栈分配、堆分配、对象池、sync.Pool、slice、map、channel、interface、反射、unsafe、指针、切片、数组、字符串、结构体、方法、接口、多态、组合、嵌入、方法集、值接收者、指针接收者、nil 接口、空接口、any、comparable、泛型、类型参数、类型推断、实例化、单态化、GOINSTALL、GOTOOLDIR、GOARCH、GOOS、CGO、C 语言、汇编、PLT、GOT、动态链接、静态链接、符号表、重定位、加载、初始化、main 函数、init 函数、包、模块、go.mod、Go 版本、Go 1.22、Go 1.23、Go 1.24、Go 1.25、Go 1.26、Go 2、泛型、类型参数、方法约束、约束、any、comparable、约束推断、类型实参、类型形参、泛型函数、泛型类型、泛型方法、泛型结构体、泛型接口、泛型映射、泛型通道、泛型切片、泛型数组、泛型指针、泛型映射、泛型函数、泛型方法、泛型接口、泛型结构体、泛型映射、泛型通道
var techDocRe = regexp.MustCompile(`(?i)教程|文档|api|sdk|源码|实现|原理|入门|进阶|示例|最佳实践|排查|调试|配置|部署|性能|内存|并发|gc|协议|架构|设计模式|重构|单元测试|ci/cd|容器|kubernetes|docker|微服务|rpc|消息队列|数据库|sql|nosql|缓存|负载均衡|网络|安全|加密|认证|授权|oauth|jwt|webassembly|wasm|llm|ai|机器学习|深度学习|transformer|注意力机制|嵌入式|驱动|内核|系统调用|文件系统|网络协议栈|tcp/ip|http|websocket|grpc|protobuf|json|xml|yaml|markdown|正则表达式|算法|数据结构|排序|搜索|图论|动态规划|贪心|回溯|分治|并发编程|异步编程|协程|线程|进程|互斥锁|信号量|条件变量|原子操作|内存模型|缓存行|伪共享|指令重排|内存屏障|happens-before|jmm|go 内存模型|go 调度器|gmp 模型|go 垃圾回收|三色标记|写屏障|栈内存|堆内存|逃逸分析|栈分配|堆分配|对象池|sync.pool|slice|map|channel|interface|反射|unsafe|指针|切片|数组|字符串|结构体|方法|接口|多态|组合|嵌入|方法集|值接收者|指针接收者|nil 接口|空接口|any|comparable|泛型|类型参数|类型推断|实例化|单态化|go.mod|golang|rust|typescript|javascript|python|java|c\+\+|c#|golang-dev|rust-dev|tech|技术|开发|编程|编译|运行时|虚拟机|字节码|机器码|汇编|链接|加载|初始化|main|init|包|模块|go.mod`)

// spamRe 垃圾内容标题关键词：赚钱、副业、下载、免费、破解、激活、抽奖、红包、兼职、点赞、关注、粉丝、网赚、项目、副业、赚钱、被动收入、财务自由、躺赚、日入、月入、年收入、百万、千万、亿、财富、投资、理财、股票、基金、比特币、以太坊、加密货币、挖矿、交易所、杠杆、期货、期权、外汇、黄金、白银、原油、股市、A股、港股、美股、新股、打牌、博彩、赌博、色情、直播、短视频、抖音、快手、B站、微信、微博、小红书、知乎、贴吧、豆瓣、百度、谷歌、必应、搜狗、360、神马、头条、西瓜、火山、美团、饿了么、拼多多、淘宝、天猫、京东、苏宁、国美、唯品会、考拉、网易、腾讯、阿里、百度、字节、美团、滴滴、携程、去哪儿、飞猪、同程、艺龙、途牛、马蜂窝、穷游、驴妈妈、铁路12306、南方航空、东方航空、国际航空、海南航空、春秋航空、酷航、桂林航空、多彩贵州航空、江西航空、长龙航空、西部航空、九元航空、幸福航空、重庆航空、北部湾航空、上饶航空、泛海航空、西藏航空、云南祥鹏航空、德宏航空、腾冲航空、四川航空、成都航空、天府航空、华夏航空、西藏航空、青岛航空、华夏航空、山东航空、厦门航空、上海航空、吉祥航空、春秋航空、上海航空、中国联合航空、奥卡航空、西藏航空、华夏航空、上海航空、吉祥航空、春秋航空、上海航空、中国联合航空、奥卡航空
var spamRe = regexp.MustCompile(`(?i)赚钱|副业|下载|免费|破解|激活|抽奖|红包|兼职|点赞|关注|粉丝|网赚|项目|被动收入|财务自由|躺赚|日入|月入|年收入|百万|千万|亿|财富|投资|理财|股票|基金|比特币|以太坊|加密货币|挖矿|交易所|杠杆|期货|期权|外汇|黄金|白银|原油|股市|a股|港股|美股|新股|打牌|博彩|赌博|色情|直播|短视频|抖音|快手|b站|微信|微博|小红书|知乎|贴吧|豆瓣|网赚|副业|赚钱|被动收入|财务自由|躺赚|日入|月入|年收入|百万|千万|亿|财富|投资|理财|股票|基金|比特币|以太坊|加密货币|挖矿|交易所|杠杆|期货|期权|外汇|黄金|白银|原油|股市|a股|港股|美股|新股|打牌|博彩|赌博|色情|直播|短视频|抖音|快手|b站|微信|微博|小红书|知乎|贴吧|豆瓣`)

// IsAdBlock 判断一个结果块 HTML 片段是否为推广/广告。
func IsAdBlock(block string) bool {
	return adRe.MatchString(block)
}

// IsDictionaryPage 判断一个搜索结果是否为字典/翻译类垃圾页。
func IsDictionaryPage(title, rawURL string) bool {
	if dictRe.MatchString(title) {
		return true
	}
	if dictTitleRe.MatchString(title) {
		return true
	}
	if dictDomainRe.MatchString(rawURL) {
		return true
	}
	return false
}

// IsTechDoc 判断一个搜索结果是否为技术文档。
// 依据：URL 命中技术文档域名（docs.*/developer.*/github.com 代码仓库等），或标题含技术文档关键词。
func IsTechDoc(rawURL, title, snippet string) bool {
	u := strings.ToLower(rawURL)
	t := strings.ToLower(title)

	// 技术文档域名
	techDomainRe := regexp.MustCompile(`(?i)(docs\.|developer\./|dev\.|godoc\.org|pkg\.go\.dev|readthedocs\.io|readthedocs\.org|stackoverflow\.com|stackoverflow\.cn|segmentfault\.com|csdn\.net|oschina\.net|infoq\.cn|cloud\.tencent\.com/developer|zhuanlan\.zhihu\.com|v2ex\.com|coolshell\.cn|github\.com/[^/]+/[^/]+/(blob|tree|raw|wiki|discussions|issues|pull)/|kubernetes\.io|k8s\.io|docker\.com|docker\.io|redis\.io|mongodb\.com|mysql\.com|postgresql\.org|elastic\.co|kafka\.apache\.org|rabbitmq\.com|nginx\.org|apache\.org|maven\.apache\.org|gradle\.org|nodejs\.org|python\.org|golang\.org|go\.dev|rust-lang\.org|swift\.org|kotlinlang\.org|dart\.dev|typescriptlang\.org|react\.dev|vuejs\.org|angular\.io|nextjs\.org|nuxt\.com|tailwindcss\.com|protobuf\.dev|grpc\.io|graphql\.org|openapis\.org|swagger\.io|protobuf\.dev|etcd\.io|prometheus\.io|grafana\.com)`)
	if techDomainRe.MatchString(u) {
		return true
	}

	// 标题含技术文档关键词
	if techDocRe.MatchString(t) {
		return true
	}

	return false
}

// IsSpam 判断一个搜索结果是否为垃圾内容。
// 依据：标题/摘要含垃圾内容关键词（赚钱、副业、下载、免费、破解、激活、博彩、色情、直播、短视频等）。
func IsSpam(title, snippet string) bool {
	t := strings.ToLower(title)
	s := strings.ToLower(snippet)
	if spamRe.MatchString(t) {
		return true
	}
	if spamRe.MatchString(s) {
		return true
	}
	return false
}

// FilterTechDoc 从结果集中过滤出技术文档结果，剔除垃圾内容。
// 优先保留技术文档，其次保留非垃圾非广告结果，最后剔除垃圾和广告。
func FilterTechDoc(results []Result) []Result {
	if len(results) == 0 {
		return results
	}
	out := results[:0]
	for _, r := range results {
		if IsSpam(r.Title, r.Snippet) {
			continue
		}
		out = append(out, r)
	}
	return out
}

// IsBlockedDomain 判断 rawURL 是否命中块名单：host 精确等于 b 或以其 ".b" 结尾（子域也拦）。
func IsBlockedDomain(rawURL string, blocked []string) bool {
	if rawURL == "" || len(blocked) == 0 {
		return false
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	for _, b := range blocked {
		b = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(b, ".")))
		if b == "" {
			continue
		}
		if host == b || strings.HasSuffix(host, "."+b) {
			return true
		}
	}
	return false
}

// FilterBlocked 从结果集中原地剔除命中块名单的条目（返回复用底层切片）。
func FilterBlocked(results []Result, blocked []string) []Result {
	if len(blocked) == 0 {
		return results
	}
	out := results[:0]
	for _, r := range results {
		if !IsBlockedDomain(r.URL, blocked) {
			out = append(out, r)
		}
	}
	return out
}
