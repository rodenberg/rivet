package interpolation

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/google/uuid"
)

// Dynamic variables give a new value each time one is used. The names are
// Bruno's (and Postman's) list.
var dynamicVariables = map[string]func() string{
	"guid":               uuid.NewString,
	"randomUUID":         uuid.NewString,
	"timestamp":          func() string { return strconv.FormatInt(time.Now().Unix(), 10) },
	"isoTimestamp":       func() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") },
	"randomNanoId":       func() string { return NanoID(21) },
	"randomAlphaNumeric": func() string { return randomFrom(alphanumeric, 1) },
	"randomBoolean":      func() string { return strconv.FormatBool(gofakeit.Bool()) },
	"randomInt":          func() string { return strconv.Itoa(gofakeit.IntRange(0, 1000)) },
	"randomColor":        gofakeit.SafeColor,
	"randomHexColor":     gofakeit.HexColor,
	"randomAbbreviation": gofakeit.HackerAbbreviation,
	"randomIP":           gofakeit.IPv4Address,
	"randomIPV4":         gofakeit.IPv4Address,
	"randomIPV6":         gofakeit.IPv6Address,
	"randomMACAddress":   gofakeit.MacAddress,
	"randomPassword":     func() string { return gofakeit.Password(true, true, true, false, false, 15) },
	"randomLocale":       gofakeit.LanguageAbbreviation,
	"randomUserAgent":    gofakeit.UserAgent,
	"randomProtocol":     func() string { return pick("http", "https") },
	"randomSemver": func() string {
		return fmt.Sprintf("%d.%d.%d", gofakeit.IntRange(0, 9), gofakeit.IntRange(0, 9), gofakeit.IntRange(0, 9))
	},
	"randomFirstName":      gofakeit.FirstName,
	"randomLastName":       gofakeit.LastName,
	"randomFullName":       gofakeit.Name,
	"randomNamePrefix":     gofakeit.NamePrefix,
	"randomNameSuffix":     gofakeit.NameSuffix,
	"randomJobArea":        gofakeit.JobDescriptor,
	"randomJobDescriptor":  gofakeit.JobDescriptor,
	"randomJobTitle":       gofakeit.JobTitle,
	"randomJobType":        gofakeit.JobLevel,
	"randomPhoneNumber":    gofakeit.PhoneFormatted,
	"randomPhoneNumberExt": func() string { return gofakeit.PhoneFormatted() + " x" + strconv.Itoa(gofakeit.IntRange(100, 9999)) },
	"randomCity":           gofakeit.City,
	"randomStreetName":     gofakeit.StreetName,
	"randomStreetAddress":  gofakeit.Street,
	"randomCountry":        gofakeit.Country,
	"randomCountryCode":    gofakeit.CountryAbr,
	"randomLatitude":       func() string { return strconv.FormatFloat(gofakeit.Latitude(), 'f', 4, 64) },
	"randomLongitude":      func() string { return strconv.FormatFloat(gofakeit.Longitude(), 'f', 4, 64) },
	"randomAvatarImage":    func() string { return imageURL("avatar") },
	"randomImageUrl":       func() string { return imageURL("image") },
	"randomAbstractImage":  func() string { return imageURL("abstract") },
	"randomAnimalsImage":   func() string { return imageURL("animals") },
	"randomBusinessImage":  func() string { return imageURL("business") },
	"randomCatsImage":      func() string { return imageURL("cats") },
	"randomCityImage":      func() string { return imageURL("city") },
	"randomFoodImage":      func() string { return imageURL("food") },
	"randomNightlifeImage": func() string { return imageURL("nightlife") },
	"randomFashionImage":   func() string { return imageURL("fashion") },
	"randomPeopleImage":    func() string { return imageURL("people") },
	"randomNatureImage":    func() string { return imageURL("nature") },
	"randomSportsImage":    func() string { return imageURL("sports") },
	"randomTransportImage": func() string { return imageURL("transport") },
	"randomImageDataUri":   imageDataURI,
	"randomBankAccount":    func() string { return gofakeit.Numerify("########") },
	"randomBankAccountName": func() string {
		return pick("Checking Account", "Savings Account", "Money Market Account", "Credit Card Account")
	},
	"randomCreditCardMask": func() string { return gofakeit.Numerify("####") },
	"randomBankAccountBic": func() string {
		return strings.ToUpper(gofakeit.Lexify("????")) + gofakeit.CountryAbr() + strings.ToUpper(gofakeit.Lexify("??"))
	},
	"randomBankAccountIban":       func() string { return gofakeit.CountryAbr() + gofakeit.Numerify("######################") },
	"randomTransactionType":       func() string { return pick("deposit", "withdrawal", "payment", "invoice") },
	"randomCurrencyCode":          gofakeit.CurrencyShort,
	"randomCurrencyName":          gofakeit.CurrencyLong,
	"randomCurrencySymbol":        func() string { return pick("$", "€", "£", "¥", "₹", "₩") },
	"randomBitcoin":               gofakeit.BitcoinAddress,
	"randomCompanyName":           gofakeit.Company,
	"randomCompanySuffix":         gofakeit.CompanySuffix,
	"randomBs":                    gofakeit.BS,
	"randomBsAdjective":           gofakeit.Adjective,
	"randomBsBuzz":                gofakeit.BuzzWord,
	"randomBsNoun":                gofakeit.Noun,
	"randomCatchPhrase":           gofakeit.Slogan,
	"randomCatchPhraseAdjective":  gofakeit.Adjective,
	"randomCatchPhraseDescriptor": gofakeit.JobDescriptor,
	"randomCatchPhraseNoun":       gofakeit.Noun,
	"randomDatabaseColumn": func() string {
		return pick("id", "title", "name", "email", "createdAt", "updatedAt", "status", "group", "token", "category")
	},
	"randomDatabaseType": func() string {
		return pick("int", "varchar", "text", "date", "boolean", "decimal", "bigint", "timestamp", "blob")
	},
	"randomDatabaseCollation": func() string {
		return pick("utf8_unicode_ci", "utf8_general_ci", "utf8_bin", "ascii_general_ci", "cp1250_bin")
	},
	"randomDatabaseEngine": func() string { return pick("InnoDB", "MyISAM", "MEMORY", "CSV", "ARCHIVE") },
	"randomDateFuture":     func() string { return gofakeit.FutureDate().UTC().Format(time.RFC1123) },
	"randomDatePast":       func() string { return gofakeit.PastDate().UTC().Format(time.RFC1123) },
	"randomDateRecent": func() string {
		return time.Now().Add(-time.Duration(gofakeit.IntRange(1, 86400)) * time.Second).UTC().Format(time.RFC1123)
	},
	"randomWeekday":      gofakeit.WeekDay,
	"randomMonth":        gofakeit.MonthString,
	"randomDomainName":   gofakeit.DomainName,
	"randomDomainSuffix": gofakeit.DomainSuffix,
	"randomDomainWord":   func() string { return strings.ToLower(gofakeit.Word()) },
	"randomEmail":        gofakeit.Email,
	"randomExampleEmail": func() string { return strings.ToLower(gofakeit.FirstName()) + "@example." + pick("com", "net", "org") },
	"randomUserName":     gofakeit.Username,
	"randomUrl":          gofakeit.URL,
	"randomFileName":     func() string { return strings.ToLower(gofakeit.Word()) + "." + gofakeit.FileExtension() },
	"randomFileType":     func() string { return strings.Split(gofakeit.FileMimeType(), "/")[0] },
	"randomFileExt":      gofakeit.FileExtension,
	"randomCommonFileName": func() string {
		return strings.ToLower(gofakeit.Word()) + "." + pick("pdf", "jpg", "png", "mp4", "txt", "zip")
	},
	"randomCommonFileType": func() string { return pick("application", "image", "text", "video", "audio") },
	"randomCommonFileExt":  func() string { return pick("pdf", "jpg", "png", "mp4", "txt", "zip", "csv") },
	"randomFilePath": func() string {
		return "/" + strings.ToLower(gofakeit.Word()) + "/" + strings.ToLower(gofakeit.Word()) + "." + gofakeit.FileExtension()
	},
	"randomDirectoryPath":    func() string { return "/" + strings.ToLower(gofakeit.Word()) + "/" + strings.ToLower(gofakeit.Word()) },
	"randomMimeType":         gofakeit.FileMimeType,
	"randomPrice":            func() string { return strconv.FormatFloat(gofakeit.Price(1, 1000), 'f', 2, 64) },
	"randomProduct":          gofakeit.ProductCategory,
	"randomProductAdjective": gofakeit.AdjectiveDescriptive,
	"randomProductMaterial":  gofakeit.ProductMaterial,
	"randomProductName":      gofakeit.ProductName,
	"randomDepartment": func() string {
		return pick("Books", "Movies", "Music", "Games", "Electronics", "Computers", "Home", "Garden", "Tools", "Grocery", "Health", "Beauty", "Toys", "Kids", "Clothing", "Shoes", "Sports", "Outdoors", "Automotive")
	},
	"randomNoun":            gofakeit.Noun,
	"randomVerb":            gofakeit.Verb,
	"randomIngverb":         gofakeit.HackeringVerb,
	"randomAdjective":       gofakeit.Adjective,
	"randomWord":            gofakeit.Word,
	"randomWords":           func() string { return words(gofakeit.Word, gofakeit.IntRange(2, 5)) },
	"randomPhrase":          gofakeit.HackerPhrase,
	"randomLoremWord":       gofakeit.LoremIpsumWord,
	"randomLoremWords":      func() string { return words(gofakeit.LoremIpsumWord, 3) },
	"randomLoremSentence":   func() string { return gofakeit.LoremIpsumSentence(gofakeit.IntRange(4, 10)) },
	"randomLoremSentences":  func() string { return gofakeit.LoremIpsumParagraph(1, gofakeit.IntRange(2, 5), 8, " ") },
	"randomLoremParagraph":  func() string { return gofakeit.LoremIpsumParagraph(1, 5, 8, "\n") },
	"randomLoremParagraphs": func() string { return gofakeit.LoremIpsumParagraph(3, 5, 8, "\n\n") },
	"randomLoremText":       func() string { return gofakeit.LoremIpsumParagraph(1, 3, 8, " ") },
	"randomLoremSlug":       func() string { return strings.ReplaceAll(words(gofakeit.LoremIpsumWord, 3), " ", "-") },
	"randomLoremLines":      func() string { return gofakeit.LoremIpsumParagraph(3, 1, 6, "\n") },
}

const alphanumeric = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// nanoIDAlphabet is nanoid's default URL-safe alphabet.
const nanoIDAlphabet = "useandom-26T198340PX75pxJACKVERYMINDBUSHWOLF_GQZbfghjklqvwyzrict"

// DynamicNames lists every dynamic variable name, without the "$".
func DynamicNames() []string {
	names := make([]string, 0, len(dynamicVariables))
	for name := range dynamicVariables {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Dynamic returns a fresh value for a dynamic variable named without "$".
func Dynamic(name string) (string, bool) {
	generate, found := dynamicVariables[name]
	if !found {
		return "", false
	}
	return generate(), true
}

// NanoID returns a random identifier of the given length, as nanoid does.
func NanoID(length int) string {
	return randomFrom(nanoIDAlphabet, length)
}

func randomFrom(alphabet string, length int) string {
	var builder strings.Builder
	limit := big.NewInt(int64(len(alphabet)))
	for index := 0; index < length; index++ {
		position, err := rand.Int(rand.Reader, limit)
		if err != nil {
			position = big.NewInt(0)
		}
		builder.WriteByte(alphabet[position.Int64()])
	}
	return builder.String()
}

func pick(choices ...string) string {
	return choices[gofakeit.IntRange(0, len(choices)-1)]
}

func words(generate func() string, count int) string {
	parts := make([]string, count)
	for index := range parts {
		parts[index] = generate()
	}
	return strings.Join(parts, " ")
}

// imageSize is the side of the placeholder images.
const imageSize = 640

func imageURL(topic string) string {
	return fmt.Sprintf("https://picsum.photos/seed/%s-%d/%d/%d", topic, gofakeit.IntRange(1, 100000), imageSize, imageSize/4*3)
}

// dataURISide keeps the generated image small.
const dataURISide = 8

func imageDataURI() string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(gofakeit.ImagePng(dataURISide, dataURISide))
}
