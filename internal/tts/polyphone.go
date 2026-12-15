package tts

import "strings"

// polyphones maps a polyphonic character to the readings (tone marks and
// all, as the stored pinyin or the chat model spells them) the speech
// engines may misread, each with a common homophone the engines always read
// with that sound. A character is replaced before synthesis whenever the
// pinyin gives one of its listed readings — including the everyday one, as
// the engines misread everyday readings too (朝 read cháo where a poem says
// zhāo) — so the pronunciation never depends on instruction-following the
// TTS models handle poorly.
var polyphones = map[rune]map[string]rune{
	'斜': {"xié": '邪'},
	'还': {"huán": '环', "hái": '孩'},
	'衰': {"cuī": '催', "shuāi": '摔'},
	'胜': {"shēng": '升', "shèng": '盛'},
	'骑': {"jì": '记', "qí": '其'},
	'见': {"xiàn": '现', "jiàn": '建'},
	'思': {"sì": '四', "sī": '斯'},
	'衣': {"yì": '易', "yī": '一'},
	'王': {"wàng": '旺', "wáng": '亡'},
	'重': {"chóng": '虫', "zhòng": '众'},
	'兴': {"xīng": '星', "xìng": '幸'},
	'数': {"shuò": '朔', "shǔ": '暑', "cù": '醋', "shù": '树'},
	'遗': {"wèi": '未', "yí": '姨'},
	'属': {"zhǔ": '煮', "shǔ": '暑'},
	'奇': {"jī": '机', "qí": '其'},
	'亡': {"wú": '吴', "wáng": '王'},
	'说': {"yuè": '悦', "shuì": '税', "shuō": '说'},
	'食': {"sì": '四', "shí": '十'},
	'饮': {"yìn": '印', "yǐn": '引'},
	'中': {"zhòng": '众', "zhōng": '钟'},
	'弹': {"tán": '谈', "dàn": '淡'},
	'和': {"hè": '贺', "huó": '活', "huò": '货', "hé": '河'},
	'荷': {"hè": '贺', "hé": '河'},
	'朝': {"zhāo": '昭', "cháo": '潮'},
	'长': {"zhǎng": '涨', "cháng": '常'},
	'露': {"lù": '路', "lòu": '漏'},
	'咽': {"yè": '夜', "yān": '烟', "yàn": '宴'},
	'教': {"jiāo": '交', "jiào": '叫'},
	'应': {"yīng": '鹰', "yìng": '硬'},
	'分': {"fèn": '奋', "fēn": '纷'},
	'论': {"lún": '伦', "lùn": '论'},
	'传': {"zhuàn": '撰', "chuán": '船'},
	'将': {"qiāng": '枪', "jiāng": '江', "jiàng": '酱'},
	'行': {"háng": '航', "xíng": '形', "hàng": '巷'},
	'从': {"cóng": '丛', "zòng": '纵'},
	'度': {"duó": '夺', "dù": '渡'},
	'量': {"liáng": '良', "liàng": '亮'},
	'相': {"xiàng": '向', "xiāng": '香'},
	'看': {"kān": '刊'},
	'发': {"fà": '法'},
	'乐': {"lè": '勒', "yuè": '悦'},
	'斗': {"dǒu": '抖', "dòu": '豆'},
	'曾': {"zēng": '增', "céng": '层'},
	'降': {"xiáng": '详', "jiàng": '匠'},
	'塞': {"sè": '色', "sài": '赛', "sāi": '腮'},
	'曲': {"qǔ": '取', "qū": '驱'},
	'藏': {"zàng": '葬', "cáng": '仓'},
	'卷': {"juǎn": '卷', "quán": '权', "juàn": '眷'},
	'妻': {"qì": '弃', "qī": '七'},
	'薄': {"bó": '伯', "bò": '簿'},
	'几': {"jī": '机', "jǐ": '几'},
	'落': {"luò": '洛', "là": '腊', "lào": '涝'},
	'血': {"xuè": '谑', "xiě": '写'},
	'提': {"dī": '低', "tí": '题'},
	'伺': {"cì": '次', "sì": '四'},
	'氏': {"zhī": '之', "shì": '世'},
	'单': {"chán": '蝉', "shàn": '善', "dān": '单'},
}

// isHan reports whether r is a CJK ideograph.
func isHan(r rune) bool {
	return r >= 0x4e00 && r <= 0x9fff
}

// IsPolyphone reports whether r has readings the speech engines may misread.
func IsPolyphone(r rune) bool {
	_, ok := polyphones[r]
	return ok
}

// Homophone returns the common homophone of r read as the given pinyin
// syllable (tone marks and all), and whether one is known.
func Homophone(r rune, reading string) (rune, bool) {
	readings, ok := polyphones[r]
	if !ok {
		return r, false
	}
	hom, ok := readings[reading]
	return hom, ok
}

// CorrectLine rewrites the polyphonic characters of text whose reading the
// stored pinyin gives, replacing each with a common homophone of that exact
// sound. A line whose syllable count does not match its ideographs is
// returned unchanged. It reports whether anything changed.
func CorrectLine(text, pinyin string) (string, bool) {
	syllables := strings.Fields(pinyin)
	chars := []rune(text)
	var han int
	for _, r := range chars {
		if isHan(r) {
			han++
		}
	}
	if han != len(syllables) || len(syllables) == 0 {
		return text, false
	}
	changed := false
	next := 0
	for i, r := range chars {
		if !isHan(r) {
			continue
		}
		if hom, ok := Homophone(r, syllables[next]); ok {
			chars[i] = hom
			changed = true
		}
		next++
	}
	return string(chars), changed
}

// CorrectChars rewrites the polyphonic characters of text that readings
// names — readings maps a character to the syllable (tone marks and all) it
// carries in this text — replacing each with a common homophone of that
// sound. Only characters the polyphone table knows are touched, so a
// mistaken reading cannot rewrite unrelated text. It reports whether
// anything changed.
func CorrectChars(text string, readings map[string]string) (string, bool) {
	if len(readings) == 0 {
		return text, false
	}
	chars := []rune(text)
	changed := false
	for i, r := range chars {
		reading, ok := readings[string(r)]
		if !ok {
			continue
		}
		if hom, ok := Homophone(r, reading); ok && hom != r {
			chars[i] = hom
			changed = true
		}
	}
	return string(chars), changed
}
