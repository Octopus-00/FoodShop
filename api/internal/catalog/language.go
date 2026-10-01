package catalog

// Language est la langue d'affichage fermée du Catalogue public. Les locales
// régionales restent une préoccupation du client ; l'API échange seulement ces
// quatre codes stables.
type Language string

const (
	LanguageFR Language = "fr"
	LanguageDE Language = "de"
	LanguageIT Language = "it"
	LanguageEN Language = "en"
)

func ParseLanguage(value string) (Language, bool) {
	language := Language(value)
	switch language {
	case LanguageFR, LanguageDE, LanguageIT, LanguageEN:
		return language, true
	default:
		return "", false
	}
}
