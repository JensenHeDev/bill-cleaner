package engine

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/JensenHeDev/bill-cleaner/internal/model"
)

type Rule struct {
	Keyword    string         `json:"keyword"`
	Category   model.Category `json:"category"`
	Confidence int            `json:"confidence"`
}

var defaults = defaultRules()

// Match business lines before generic merchants, including when a bank puts
// the parent company in Merchant and the actual purchase in Description.
func defaultRules() []Rule {
	var rules []Rule
	add := func(category model.Category, confidence int, keywords string) {
		for word := range strings.SplitSeq(keywords, "、") {
			rules = append(rules, Rule{strings.ToLower(word), category, confidence})
		}
	}
	add(model.Medical, 97, "美团买药、京东买药、淘宝买药、美团大药房、美团健康、美团体检、京东健康、京东大药房、阿里健康")
	add(model.Transport, 96, "美团单车、美团电单车、美团骑行、京东打车、美团打车、美团快车、美团火车票、美团机票、飞猪机票、飞猪火车票、高德打车、携程机票、携程火车票、去哪儿机票")
	add(model.Entertainment, 96, "美团门票、美团酒店、美团民宿、美团景点、猫眼、美团KTV、美团洗浴、美团足疗、淘票票、大麦、飞猪酒店、飞猪门票")
	add(model.Dining, 96, "美团外卖、美团美食、淘宝外卖、淘宝闪购外卖、京东秒送外卖、美团餐饮、美团团购、大众点评、京东外卖、饿了么、上海拉扎斯、拉扎斯信息科技")
	add(model.Shopping, 95, "美团极速优鲜、美团买菜、小象超市、美团优选、美团闪购、美团超市、美团百货、京东超市、京东到家、京东小时购、七鲜、7FRESH、京东物流、京东快递、淘宝买菜、淘宝闪购、淘鲜达、盒马、闲鱼、菜鸟、多多买菜")

	add(model.Medical, 95, "医院、门诊、挂号、医保、体检、诊所、口腔、牙科、眼科、老百姓大药房、大药房、药房、药店、医药、益丰、一心堂、叮当快药")
	add(model.Social, 93, "微信红包、红包、礼金、份子钱、聚会、聚餐、转账给、亲属卡、礼物、鲜花、花店、公益、捐款")
	add(model.Transport, 94, "地铁、公交、轨道交通、交通卡、乘车码、打车、网约车、出租车、滴滴、花小猪、曹操出行、T3出行、享道出行、神州专车、哈啰、青桔、共享单车、单车、铁路、12306、高铁、火车票、机票、航空、机场")
	add(model.Transport, 92, "加油、中国石油、中石化、中海油、充电桩、特来电、星星充电、停车、高速、ETC、过路费、交管12123、租车、洗车、养车、途虎")
	add(model.Housing, 94, "房租、租金、物业、水费、电费、燃气、煤气、暖气、供暖、宽带、话费充值、话费、流量、通讯、联通、电信、家居、宜家、装修、五金、家政、保洁")
	add(model.Entertainment, 94, "App Store、iCloud、Apple Music、电影、万达影城、影城、影院、腾讯游戏、网易游戏、游戏、Steam、PlayStation、Nintendo、充值点券、视频会员、爱奇艺、腾讯视频、优酷、哔哩哔哩、B站、网易云音乐、QQ音乐")
	add(model.Entertainment, 91, "演出、演唱会、剧本杀、密室、桌游、网吧、台球、健身、游泳、酒店、民宿、景区、门票、旅游")
	add(model.Dining, 94, "麦当劳、肯德基、必胜客、汉堡王、瑞幸、星巴克、霸王茶姬、喜茶、奈雪、蜜雪冰城、古茗、沪上阿姨、茶百道、库迪")
	add(model.Dining, 92, "餐饮、餐馆、餐厅、食堂、早餐、午餐、晚餐、夜宵、火锅、烧烤、烤肉、奶茶、茶饮、饮品、烘焙、面包、蛋糕、甜品、外卖、咖啡、面馆、饭店、快餐、小吃、饺子、米线、麻辣烫")
	add(model.Shopping, 92, "超市、百货、便利店、7-11、罗森、全家、美宜佳、商场、山姆、开市客、Costco、永辉、大润发、沃尔玛、物美、屈臣氏、名创优品、无印良品、优衣库、迪卡侬、Apple Store、苹果电子产品、小米、华为、服饰、鞋帽、数码、家电、日用品、顺丰、中通、圆通、韵达、邮政")
	add(model.Housing, 86, "移动")
	add(model.Entertainment, 88, "携程、去哪儿、飞猪、同程")
	add(model.Shopping, 88, "京东商城、京东自营、京东世纪贸易、浙江淘宝网络、浙江天猫网络、拼多多、上海寻梦、抖音电商、抖音小店、合众易宝、快手小店、唯品会、得物、网银在线、京东、天猫、淘宝、购物、商城、电商")
	add(model.Dining, 82, "美团、三快在线")
	return rules
}

func validateRules(rules []Rule) error {
	for _, r := range rules {
		if strings.TrimSpace(r.Keyword) == "" || !r.Category.Valid() || r.Confidence < 1 || r.Confidence > 100 {
			return errors.New("rule requires keyword, standard category and confidence 1..100")
		}
	}
	return nil
}

var transferActions = strings.Fields(`
购汇还款 信用卡还款 还信用卡 信用卡自动还款 自动还款 花呗还款 花呗自动还款 借呗还款 白条还款 京东白条还款 金条还款 美团月付还款 月付还款 分期还款 刷卡金入账
账户互转 本人转账 跨行转账 跨行汇款 他行汇入 网银转账 手机银行转账 银联入账 银证转账 网商银行转账 提现 零钱提现 余额提现
理财转入 理财转出 理财申购 理财赎回 基金申购 基金赎回 余额宝转入 余额宝转出 余利宝转入 余利宝转出 零钱通转入 零钱通转出`)

var incomeKeywords = strings.Fields("工资 代发 薪资 奖金 报销 公积金 结息 利息 分红 退税")
var savingsProducts = []string{"京东小金库", "朝朝宝", "活期宝"}
var savingsActions = []string{"转入", "转出", "申购", "赎回", "存入", "取出"}
var transferSpaces = strings.NewReplacer(" ", "", "　", "", "\t", "", "\n", "", "\r", "")

func containsAny(text string, words []string) bool {
	for _, word := range words {
		if strings.Contains(text, word) {
			return true
		}
	}
	return false
}

// A payment instrument alone is not a repayment. Keep refunds, service
// charges, interest and ordinary purchases separate from capital movements.
func internalTransfer(t model.Transaction) bool {
	if merchantReceipt(t) {
		return false
	}
	if t.Kind == model.Transfer || t.Kind == model.Refund {
		return t.Kind == model.Transfer
	}
	text := transferSpaces.Replace(t.Merchant + t.Description)
	if strings.Contains(text, "手续费") || strings.Contains(text, "服务费") {
		return false
	}
	if containsAny(text, transferActions) {
		return true
	}
	if !containsAny(text, savingsProducts) || containsAny(text, incomeKeywords) || strings.Contains(text, "收益") {
		return false
	}
	if containsAny(text, savingsActions) {
		return true
	}
	// A standalone product label can identify a sweep. A merchant order
	// merely mentioning that product as the funding source cannot.
	return slices.Contains(savingsProducts, text) ||
		(slices.Contains(savingsProducts, transferSpaces.Replace(t.Description)) &&
			(strings.HasSuffix(t.Merchant, "银行") || slices.Contains([]string{"京东", "京东金融", "支付宝", "财付通", "微信支付"}, t.Merchant)))
}

// Remove generic payment and bank labels only for built-in classification.
var paymentLabels = strings.NewReplacer("美团支付", "", "京东支付", "", "淘宝支付", "", "移动支付", "", "移动银行", "", "邮政储蓄银行", "", "邮政储蓄", "", "邮政银行", "")

func classify(t *model.Transaction, custom []Rule) string {
	if internalTransfer(*t) {
		t.Kind = model.Transfer
		t.Category = model.Other
		t.Confidence = 100
		return "内部划转或还款"
	}
	text := strings.ToLower(t.Merchant + " " + t.Description)
	apply := func(rules []Rule, user bool) string {
		for i, r := range rules {
			if strings.Contains(text, r.Keyword) {
				t.Category = r.Category
				t.Confidence = r.Confidence
				if user {
					return "自定义规则 " + strconv.Itoa(i+1)
				}
				return "关键词 · " + r.Keyword
			}
		}
		return ""
	}
	if label := apply(custom, true); label != "" {
		return label
	}
	if t.Kind == model.Income && containsAny(text, incomeKeywords) {
		t.Confidence = 96
		return "收入关键词"
	}
	// Platform and sub-business may be split between two columns.
	text = paymentLabels.Replace(strings.ToLower(t.Merchant + t.Description))
	if label := apply(defaults, false); label != "" {
		return label
	}
	if t.Platform != "" {
		text = strings.ToLower(t.Platform)
		if label := apply(defaults, false); label != "" {
			return "订单平台 · " + t.Platform
		}
	}
	if t.Category == model.Other {
		// Leave unmatched refunds unscored until their original is known.
		t.Confidence = 30
		if t.Kind == model.Refund {
			t.Confidence = 0
		}
		return "未匹配明确分类"
	}
	return "沿用导入分类"
}
