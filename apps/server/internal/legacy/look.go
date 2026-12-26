package legacy

import (
	"regexp"
	"strings"
)

// iconNames maps the old Material icon names to the icons of the new set.
var iconNames = func() map[string]string {
	groups := map[string]string{
		"food":      "restaurant fastfood local_pizza lunch_dining dinner_dining breakfast_dining cake icecream ramen_dining food",
		"coffee":    "local_cafe coffee",
		"beer":      "local_bar celebration",
		"cart":      "shopping_cart store storefront",
		"bag":       "shopping_bag local_mall bag",
		"shirt":     "checkroom",
		"car":       "directions_car directions_bus directions_subway local_taxi train local_shipping commute car",
		"motorbike": "two_wheeler",
		"bike":      "directions_bike",
		"fuel":      "local_gas_station",
		"bill":      "receipt receipt_long bill",
		"bulb":      "lightbulb electrical_services",
		"drop":      "water_drop",
		"wifi":      "wifi router cell_tower",
		"film":      "movie theaters attractions film",
		"tv":        "tv",
		"music":     "music_note",
		"game":      "videogame_asset sports_esports sports_soccer sports_basketball casino",
		"house":     "home hotel house",
		"heart":     "favorite spa favorite_border heart",
		"pill":      "local_hospital medication medical_services vaccines healing",
		"dumbbell":  "fitness_center",
		"paw":       "pets",
		"school":    "school",
		"gift":      "card_giftcard redeem gift",
		"charity":   "volunteer_activism handshake",
		"plane":     "flight beach_access plane",
		"suitcase":  "luggage",
		"mobile":    "phone_android mobile",
		"money":     "attach_money money payments paid cash",
		"bank":      "account_balance bank",
		"card":      "credit_card",
		"wallet":    "account_balance_wallet wallet",
		"phone":     "phone e_wallet ewallet",
		"piggy":     "savings",
		"growth":    "trending_up",
		"briefcase": "work business_center",
		"star":      "star",
		"coin":      "currency_exchange coin",
	}
	names := map[string]string{}
	for icon, old := range groups {
		for name := range strings.FieldsSeq(old) {
			names[name] = icon
		}
	}
	return names
}()

// icon translates an old icon name, or returns the fallback for unknown ones.
func icon(old, fallback string) string {
	if name, ok := iconNames[strings.ToLower(strings.TrimSpace(old))]; ok {
		return name
	}
	return fallback
}

var colorPattern = regexp.MustCompile(`^#(?:[0-9A-Fa-f]{2})?([0-9A-Fa-f]{6})$`)

// color drops the opacity of an old #AARRGGBB color, or returns the fallback for unusable ones.
func color(old, fallback string) string {
	match := colorPattern.FindStringSubmatch(strings.TrimSpace(old))
	if match == nil {
		return fallback
	}
	return "#" + strings.ToUpper(match[1])
}
