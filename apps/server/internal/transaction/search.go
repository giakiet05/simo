package transaction

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"simo/server/internal/calendar"
	"simo/server/internal/category"
	"simo/server/internal/fold"
	"simo/server/internal/money"
)

const (
	maxSearch   = 200 // longer input is cut
	maxPhrase   = 4   // words of the longest phrase, "7 ngay gan day"
	minInside   = 3   // shortest text also found in the middle of a word
	minPrefix   = 3   // shortest beginning of a kind that counts, "chi"
	minJoined   = 4   // shortest word also found across spaces, "cafe" in "ca phe"
	minTypo     = 4   // shortest word that may contain a mistake
	minTwoTypos = 8   // from here two mistakes are allowed
	maxWord     = 64  // longest word compared for mistakes
)

// textSQL is everything readable about a transaction, with the label the apps show when
// there is no category. The bar keeps fields apart and
// the empty first one puts a space before every word.
const textSQL = `concat_ws(' | ', '', t.note, c.name, w.name, d.name,
	CASE WHEN t.kind <> 'transfer' AND t.category_id IS NULL THEN 'Chưa phân loại' END)`

// term is one thing the user is looking for. A transaction matches when any of its
// readings fits, and a search matches when every term does.
type term struct {
	text   string // without accents or case; also found as plain text
	kind   string
	amount money.Amount // exactly this much
	digits string       // the amount starts like this
	when   *when
}

// when is a point or stretch of time. Zero parts do not filter.
type when struct {
	from, to         calendar.Date
	day, month, year int
	weekday          int // ISO, 1 is Monday
	orWeekday        int // "t7" is July or a Saturday
}

// parseSearch splits what was typed into terms. The longest phrase wins, so "tháng 12"
// is a month and not the word "tháng" and the number 12.
func parseSearch(query string, today calendar.Date) []term {
	runes := []rune(query)
	words := strings.Fields(fold.String(string(runes[:min(len(runes), maxSearch)])))
	for index, word := range words {
		words[index] = strings.Trim(word, ",;")
	}
	words = slices.DeleteFunc(words, func(word string) bool { return word == "" })
	terms := []term{}
	for len(words) > 0 {
		used := 1
		item := term{text: words[0]}
		for size := min(maxPhrase, len(words)); size > 0; size-- {
			text := strings.Join(words[:size], " ")
			found, ok := readPhrase(text, size, today)
			if !ok && size == len(words) {
				// Only the end of the search can still be in the middle of typing.
				found.when = readUnfinished(text, today)
				ok = found.when != nil
			}
			if ok {
				item, used = found, size
				break
			}
		}
		terms = append(terms, item)
		words = words[used:]
	}
	return terms
}

// readPhrase recognizes a time, an amount or a kind written with exactly these words.
func readPhrase(text string, words int, today calendar.Date) (term, bool) {
	item := term{text: text, when: readTime(text, today)}
	if words <= 2 {
		item.kind = readKind(text)
		item.amount, item.digits = readAmount(text)
	}
	return item, item.when != nil || item.kind != "" || item.amount > 0 || item.digits != ""
}

// readKind understands the names of the three kinds, also while they are being typed.
func readKind(text string) string {
	for _, item := range []struct{ label, english, kind string }{
		{"chi tieu", "expense", category.Expense}, {"thu nhap", "income", category.Income}, {"hoan tien", "refund", Refund}, {"chuyen tien", "transfer", Transfer},
	} {
		if text == item.english || (len(text) >= minPrefix && strings.HasPrefix(item.label, text)) {
			return item.kind
		}
	}
	return ""
}

var digitsPattern = regexp.MustCompile(`^\d+([.,]\d*)*$`)

// readAmount understands "50k", "1.5 trieu" and "25,000d" as exact amounts, and bare
// digits as the beginning of one, so results appear while the number is being typed.
func readAmount(text string) (exact money.Amount, start string) {
	text = strings.TrimLeft(text, "+-−")
	if digitsPattern.MatchString(text) {
		return 0, strings.NewReplacer(".", "", ",", "").Replace(text)
	}
	for _, currency := range []string{"vnd", "dong"} {
		text = strings.TrimSpace(strings.TrimSuffix(text, currency))
	}
	exact, _ = money.ParseHuman(text)
	return exact, ""
}

var (
	datePattern  = regexp.MustCompile(`^(?:ngay )?(\d{1,2})[/-](\d{1,2})(?:[/-](\d{4}))?$`)
	isoPattern   = regexp.MustCompile(`^(\d{4})-(\d{1,2})(?:-(\d{1,2}))?$`)
	monthPattern = regexp.MustCompile(`^(?:(?:thang )?(\d{1,2})[/-](\d{4})|thang (\d{1,2}))$`)
	dayPattern   = regexp.MustCompile(`^ngay (\d{1,2})$`)
	yearPattern  = regexp.MustCompile(`^(?:nam )?((?:19|20)\d{2})$`)
	shortPattern = regexp.MustCompile(`^t(\d{1,2})$`)
	agoPattern   = regexp.MustCompile(`^(\d{1,3}) ngay (truoc|qua|gan day)$`)

	weekdays = map[string]int{
		"thu hai": 1, "thu 2": 1, "monday": 1, "thu ba": 2, "thu 3": 2, "tuesday": 2, "thu tu": 3, "thu 4": 3, "wednesday": 3,
		"thu nam": 4, "thu 5": 4, "thursday": 4, "thu sau": 5, "thu 6": 5, "friday": 5, "thu bay": 6, "thu 7": 6, "saturday": 6,
		"chu nhat": 7, "cn": 7, "sunday": 7,
	}
	englishMonths = map[string]int{
		"january": 1, "february": 2, "march": 3, "april": 4, "june": 6, "july": 7, "august": 8,
		"september": 9, "october": 10, "november": 11, "december": 12,
	}
)

// readTime understands dates, months, years, weekdays and words such as "hom qua". It
// returns nil for anything else.
func readTime(text string, today calendar.Date) *when {
	span := func(from, to calendar.Date) *when { return &when{from: from, to: to} }
	month := today.Month()
	monday := today.AddDays(1 - today.ISOWeekday())
	year := func(value int) *when { return &when{year: value} }
	switch text {
	case "hom nay", "today":
		return span(today, today)
	case "hom qua", "yesterday":
		return span(today.AddDays(-1), today.AddDays(-1))
	case "hom kia":
		return span(today.AddDays(-2), today.AddDays(-2))
	case "tuan nay", "this week":
		return span(monday, monday.AddDays(6))
	case "tuan truoc", "tuan roi", "last week":
		return span(monday.AddDays(-7), monday.AddDays(-1))
	case "thang nay", "this month":
		return span(month.First(), month.Last())
	case "thang truoc", "thang roi", "last month":
		return span(month.Add(-1).First(), month.Add(-1).Last())
	case "nam nay", "this year":
		return year(today.Year())
	case "nam ngoai", "nam truoc", "nam roi", "last year":
		return year(today.Year() - 1)
	}
	if weekday := weekdays[text]; weekday > 0 {
		return &when{weekday: weekday}
	}
	if number := englishMonths[text]; number > 0 {
		return &when{month: number}
	}
	if part := agoPattern.FindStringSubmatch(text); part != nil {
		days := number(part[1])
		if part[2] == "truoc" {
			return span(today.AddDays(-days), today.AddDays(-days))
		}
		return span(today.AddDays(1-days), today)
	}
	result := &when{}
	if part := datePattern.FindStringSubmatch(text); part != nil {
		result.day, result.month, result.year = number(part[1]), number(part[2]), number(part[3])
	} else if part := isoPattern.FindStringSubmatch(text); part != nil {
		result.year, result.month, result.day = number(part[1]), number(part[2]), number(part[3])
	} else if part := monthPattern.FindStringSubmatch(text); part != nil {
		result.month, result.year = number(part[1]+part[3]), number(part[2])
	} else if part := dayPattern.FindStringSubmatch(text); part != nil {
		result.day = number(part[1])
	} else if part := yearPattern.FindStringSubmatch(text); part != nil {
		result.year = number(part[1])
	} else if part := shortPattern.FindStringSubmatch(text); part != nil {
		result.month = number(part[1])
		if result.month >= 2 && result.month <= 7 {
			result.orWeekday = result.month - 1
		}
	}
	if *result == (when{}) || result.day > 31 || result.month > int(time.December) {
		return nil
	}
	return result
}

// readUnfinished understands the beginning of "hom qua", "tuan nay" or "thang truoc" once
// its first word is complete. It covers every time the phrase can still become, so "hom"
// is the last three days and "hom q" only yesterday.
//
// "thu" and "nam" are left out: they would match every day, and people are called Nam.
func readUnfinished(text string, today calendar.Date) *when {
	var result *when
	for _, phrase := range []string{"hom nay", "hom qua", "hom kia", "tuan nay", "tuan truoc", "thang nay", "thang truoc"} {
		first, _, _ := strings.Cut(phrase, " ")
		if !strings.HasPrefix(phrase, text) || len(text) < len(first) {
			continue
		}
		next := readTime(phrase, today)
		if result == nil {
			result = next
			continue
		}
		// The candidates follow each other without a gap, so together they are one stretch.
		if next.from.Before(result.from) {
			result.from = next.from
		}
		if next.to.After(result.to) {
			result.to = next.to
		}
	}
	return result
}

// number reads digits a pattern has already checked. A part that was left out is 0.
func number(digits string) int {
	value, err := strconv.Atoi(digits)
	if err != nil {
		return 0
	}
	return value
}

var (
	likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	sounds      = strings.NewReplacer("kh", "kh", "ph", "f", "k", "c", "q", "c", "y", "i")
)

// soundKey spells text the way it sounds, so "caphe", "cafe" and "kafe" are the same.
// It must match the SQL function sound_key; text is already without accents or case.
func soundKey(text string) string { return sounds.Replace(text) }

// add appends the condition of one term. With typos, words that are almost the same
// count as well.
func (t term) add(c *conditions, typos bool) {
	outer := c.parts
	c.parts = nil
	contains := func(text string) string {
		start := "%"
		if len(t.text) < minInside {
			start = "% "
		}
		return start + likeEscaper.Replace(text) + "%"
	}
	c.add("unaccent(lower("+textSQL+")) LIKE %s", contains(t.text))
	key := soundKey(t.text)
	c.add("sound_key("+textSQL+") LIKE %s", contains(key))
	if joined := strings.ReplaceAll(key, " ", ""); len(joined) >= minJoined {
		c.add("replace(sound_key("+textSQL+"), ' ', '') LIKE %s", contains(joined))
	}
	if t.kind != "" {
		c.add("t.kind = %s", t.kind)
	}
	if t.amount > 0 {
		c.add("t.amount = %s", t.amount)
	}
	if t.digits != "" {
		c.add("trunc(t.amount)::text LIKE %s", t.digits+"%")
	}
	if t.when != nil {
		t.when.add(c)
	}
	if typos && len(key) >= minTypo && len(key) <= maxWord && t.digits == "" {
		allowed := 1
		if len(key) >= minTwoTypos {
			allowed = 2
		}
		c.add(`EXISTS (SELECT 1 FROM regexp_split_to_table(sound_key(`+textSQL+`), '[^a-z0-9]+') word
			WHERE levenshtein_less_equal(left(word, `+strconv.Itoa(maxWord)+`), %s, %s) <= %s)`, key, allowed, allowed)
	}
	c.parts = append(outer, "("+strings.Join(c.parts, " OR ")+")")
}

// add appends the condition of a time.
func (w when) add(c *conditions) {
	outer := c.parts
	c.parts = nil
	if !w.from.IsZero() {
		c.add("t.occurred_on BETWEEN %s AND %s", w.from, w.to)
	}
	for _, part := range []struct {
		field string
		value int
	}{{"DAY", w.day}, {"MONTH", w.month}, {"YEAR", w.year}, {"ISODOW", w.weekday}} {
		if part.value > 0 {
			c.add("EXTRACT("+part.field+" FROM t.occurred_on) = %s", part.value)
		}
	}
	condition := "(" + strings.Join(c.parts, " AND ") + ")"
	c.parts = nil
	if w.orWeekday > 0 {
		c.add("EXTRACT(ISODOW FROM t.occurred_on) = %s", w.orWeekday)
	}
	c.parts = append(append(outer, condition), c.parts...)
}
