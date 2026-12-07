package csl

// Variable represents a CSL variable name (standard, page, number, date, or name).
type Variable string

// Standard CSL 1.0.2 string variables.
const (
	VarAbstract               Variable = "abstract"
	VarAnnote                 Variable = "annote"
	VarArchive                Variable = "archive"
	VarArchiveCollection      Variable = "archive_collection"
	VarArchiveLocation        Variable = "archive_location"
	VarArchivePlace           Variable = "archive-place"
	VarAuthority              Variable = "authority"
	VarCallNumber             Variable = "call-number"
	VarCitationKey            Variable = "citation-key"
	VarCitationLabel          Variable = "citation-label"
	VarCollectionTitle        Variable = "collection-title"
	VarContainerTitle         Variable = "container-title"
	VarContainerTitleShort    Variable = "container-title-short"
	VarDimensions             Variable = "dimensions"
	VarDivision               Variable = "division"
	VarDOI                    Variable = "DOI"
	VarEvent                  Variable = "event"
	VarEventTitle             Variable = "event-title"
	VarEventPlace             Variable = "event-place"
	VarGenre                  Variable = "genre"
	VarISBN                   Variable = "ISBN"
	VarISSN                   Variable = "ISSN"
	VarJurisdiction           Variable = "jurisdiction"
	VarKeyword                Variable = "keyword"
	VarLanguage               Variable = "language"
	VarLicense                Variable = "license"
	VarMedium                 Variable = "medium"
	VarNote                   Variable = "note"
	VarOriginalPublisher      Variable = "original-publisher"
	VarOriginalPublisherPlace Variable = "original-publisher-place"
	VarOriginalTitle          Variable = "original-title"
	VarPartTitle              Variable = "part-title"
	VarPMCID                  Variable = "PMCID"
	VarPMID                   Variable = "PMID"
	VarPublisher              Variable = "publisher"
	VarPublisherPlace         Variable = "publisher-place"
	VarReferences             Variable = "references"
	VarReviewedGenre          Variable = "reviewed-genre"
	VarReviewedTitle          Variable = "reviewed-title"
	VarScale                  Variable = "scale"
	VarSource                 Variable = "source"
	VarStatus                 Variable = "status"
	VarTitle                  Variable = "title"
	VarTitleShort             Variable = "title-short"
	VarURL                    Variable = "URL"
	VarVolumeTitle            Variable = "volume-title"
	VarYearSuffix             Variable = "year-suffix"
)

// Standard CSL 1.0.2 page-range variable.
const (
	VarPage Variable = "page"
)

// Standard CSL 1.0.2 number variables.
const (
	VarChapterNumber            Variable = "chapter-number"
	VarCitationNumber           Variable = "citation-number"
	VarCollectionNumber         Variable = "collection-number"
	VarEdition                  Variable = "edition"
	VarFirstReferenceNoteNumber Variable = "first-reference-note-number"
	VarIssue                    Variable = "issue"
	VarLocator                  Variable = "locator"
	VarNumber                   Variable = "number"
	VarNumberOfPages            Variable = "number-of-pages"
	VarNumberOfVolumes          Variable = "number-of-volumes"
	VarPageFirst                Variable = "page-first"
	VarPartNumber               Variable = "part-number"
	VarPrintingNumber           Variable = "printing-number"
	VarSection                  Variable = "section"
	VarSupplementNumber         Variable = "supplement-number"
	VarVersion                  Variable = "version"
	VarVolume                   Variable = "volume"
)

// Standard CSL 1.0.2 date variables.
const (
	VarAccessed      Variable = "accessed"
	VarAvailableDate Variable = "available-date"
	VarEventDate     Variable = "event-date"
	VarIssued        Variable = "issued"
	VarOriginalDate  Variable = "original-date"
	VarSubmitted     Variable = "submitted"
)

// Standard CSL 1.0.2 personal and institutional name variables.
const (
	VarAuthor            Variable = "author"
	VarChair             Variable = "chair"
	VarCollectionEditor  Variable = "collection-editor"
	VarCompiler          Variable = "compiler"
	VarComposer          Variable = "composer"
	VarContainerAuthor   Variable = "container-author"
	VarContributor       Variable = "contributor"
	VarCurator           Variable = "curator"
	VarDirector          Variable = "director"
	VarEditor            Variable = "editor"
	VarEditorialDirector Variable = "editorial-director"
	VarEditorTranslator  Variable = "editor-translator"
	VarExecutiveProducer Variable = "executive-producer"
	VarGuest             Variable = "guest"
	VarHost              Variable = "host"
	VarIllustrator       Variable = "illustrator"
	VarInterviewer       Variable = "interviewer"
	VarNarrator          Variable = "narrator"
	VarOrganizer         Variable = "organizer"
	VarOriginalAuthor    Variable = "original-author"
	VarPerformer         Variable = "performer"
	VarProducer          Variable = "producer"
	VarRecipient         Variable = "recipient"
	VarReviewedAuthor    Variable = "reviewed-author"
	VarScriptWriter      Variable = "script-writer"
	VarSeriesCreator     Variable = "series-creator"
	VarTranslator        Variable = "translator"
)

// IsDate reports whether v is a CSL date variable.
func (v Variable) IsDate() bool {
	switch v {
	case VarAccessed, VarAvailableDate, VarEventDate, VarIssued, VarOriginalDate, VarSubmitted:
		return true
	}
	return false
}

// IsName reports whether v is a CSL name variable.
func (v Variable) IsName() bool {
	switch v {
	case VarAuthor, VarChair, VarCollectionEditor, VarCompiler, VarComposer,
		VarContainerAuthor, VarContributor, VarCurator, VarDirector, VarEditor,
		VarEditorialDirector, VarEditorTranslator, VarExecutiveProducer, VarGuest,
		VarHost, VarIllustrator, VarInterviewer, VarNarrator, VarOrganizer,
		VarOriginalAuthor, VarPerformer, VarProducer, VarRecipient, VarReviewedAuthor,
		VarScriptWriter, VarSeriesCreator, VarTranslator:
		return true
	}
	return false
}

// IsNumber reports whether v is a CSL number or page variable.
func (v Variable) IsNumber() bool {
	switch v {
	case VarPage, VarChapterNumber, VarCitationNumber, VarCollectionNumber,
		VarEdition, VarFirstReferenceNoteNumber, VarIssue, VarLocator, VarNumber,
		VarNumberOfPages, VarNumberOfVolumes, VarPageFirst, VarPartNumber,
		VarPrintingNumber, VarSection, VarSupplementNumber, VarVersion, VarVolume:
		return true
	}
	return false
}

// IsNumberOf reports whether v is a "number-of-*" variable.
func (v Variable) IsNumberOf() bool {
	return v == VarNumberOfPages || v == VarNumberOfVolumes
}

// Kind represents a CSL item type (entry kind).
type Kind string

// Standard CSL 1.0.2 item types (entry kinds).
const (
	KindArticle               Kind = "article"
	KindArticleJournal        Kind = "article-journal"
	KindArticleMagazine       Kind = "article-magazine"
	KindArticleNewspaper      Kind = "article-newspaper"
	KindBill                  Kind = "bill"
	KindBook                  Kind = "book"
	KindBroadcast             Kind = "broadcast"
	KindChapter               Kind = "chapter"
	KindClassic               Kind = "classic"
	KindCollection            Kind = "collection"
	KindDataset               Kind = "dataset"
	KindDocument              Kind = "document"
	KindEntry                 Kind = "entry"
	KindEntryDictionary       Kind = "entry-dictionary"
	KindEntryEncyclopedia     Kind = "entry-encyclopedia"
	KindEvent                 Kind = "event"
	KindFigure                Kind = "figure"
	KindGraphic               Kind = "graphic"
	KindHearing               Kind = "hearing"
	KindInterview             Kind = "interview"
	KindLegalCase             Kind = "legal_case"
	KindLegislation           Kind = "legislation"
	KindManuscript            Kind = "manuscript"
	KindMap                   Kind = "map"
	KindMotionPicture         Kind = "motion_picture"
	KindMusicalScore          Kind = "musical_score"
	KindPamphlet              Kind = "pamphlet"
	KindPaperConference       Kind = "paper-conference"
	KindPatent                Kind = "patent"
	KindPerformance           Kind = "performance"
	KindPeriodical            Kind = "periodical"
	KindPersonalCommunication Kind = "personal_communication"
	KindPost                  Kind = "post"
	KindPostWeblog            Kind = "post-weblog"
	KindRegulation            Kind = "regulation"
	KindReport                Kind = "report"
	KindReview                Kind = "review"
	KindReviewBook            Kind = "review-book"
	KindSoftware              Kind = "software"
	KindSong                  Kind = "song"
	KindSpeech                Kind = "speech"
	KindStandard              Kind = "standard"
	KindThesis                Kind = "thesis"
	KindTreaty                Kind = "treaty"
	KindWebpage               Kind = "webpage"
)

// Locator represents a CSL locator type.
type Locator string

// Standard CSL 1.0.2 citation locator types.
const (
	LocatorAct            Locator = "act"
	LocatorAppendix       Locator = "appendix"
	LocatorArticleLocator Locator = "article-locator"
	LocatorBook           Locator = "book"
	LocatorCanon          Locator = "canon"
	LocatorChapter        Locator = "chapter"
	LocatorColumn         Locator = "column"
	LocatorElocation      Locator = "elocation"
	LocatorEquation       Locator = "equation"
	LocatorFigure         Locator = "figure"
	LocatorFolio          Locator = "folio"
	LocatorIssue          Locator = "issue"
	LocatorLine           Locator = "line"
	LocatorNote           Locator = "note"
	LocatorOpus           Locator = "opus"
	LocatorPage           Locator = "page"
	LocatorParagraph      Locator = "paragraph"
	LocatorPart           Locator = "part"
	LocatorRule           Locator = "rule"
	LocatorScene          Locator = "scene"
	LocatorSection        Locator = "section"
	LocatorSubVerbo       Locator = "sub-verbo"
	LocatorSupplement     Locator = "supplement"
	LocatorTable          Locator = "table"
	LocatorTimestamp      Locator = "timestamp"
	LocatorTitle          Locator = "title"
	LocatorTitleLocator   Locator = "title-locator"
	LocatorVerse          Locator = "verse"
	LocatorVolume         Locator = "volume"
)

// NormalizeLocator canonicalizes legacy locator names such as "sub verbo".
func NormalizeLocator(s string) Locator {
	if s == "sub verbo" {
		return LocatorSubVerbo
	}
	return Locator(s)
}

// Term represents a localized CSL term name.
type Term string

// Built-in CSL 1.0.2 localized term identifiers.
const (
	TermOpenQuote              Term = "open-quote"
	TermCloseQuote             Term = "close-quote"
	TermOpenInnerQuote         Term = "open-inner-quote"
	TermCloseInnerQuote        Term = "close-inner-quote"
	TermPageRangeDelimiter     Term = "page-range-delimiter"
	TermCitationRangeDelimiter Term = "citation-range-delimiter"
	TermColon                  Term = "colon"
	TermComma                  Term = "comma"
	TermSemicolon              Term = "semicolon"

	TermAnd            Term = "and"
	TermAndOthers      Term = "and others"
	TermAnonymous      Term = "anonymous"
	TermEtAl           Term = "et-al"
	TermIbid           Term = "ibid"
	TermNoDate         Term = "no date"
	TermCirca          Term = "circa"
	TermAD             Term = "ad"
	TermBC             Term = "bc"
	TermBCE            Term = "bce"
	TermCE             Term = "ce"
	TermOrdinal        Term = "ordinal"
	TermIn             Term = "in"
	TermRetrieved      Term = "retrieved"
	TermFrom           Term = "from"
	TermAccessed       Term = "accessed"
	TermAvailableAt    Term = "available at"
	TermPage           Term = "page"
	TermSubVerbo       Term = "sub-verbo"
	TermEditorTrans    Term = "editortranslator"
	TermEditorTransHyp Term = "editor-translator"
)

// MonthTerm returns the CSL term name for month m (1..12).
func MonthTerm(m int) Term {
	if m < 1 || m > 12 {
		return ""
	}
	const digits = "0123456789"
	return Term("month-" + string([]byte{digits[m/10], digits[m%10]}))
}

// SeasonTerm returns the CSL term name for season s (1..4).
func SeasonTerm(s int) Term {
	if s < 1 || s > 4 {
		return ""
	}
	const digits = "0123456789"
	return Term("season-0" + string([]byte{digits[s]}))
}

// OrdinalTerm returns the CSL term name "ordinal-NN" for n (0..99).
func OrdinalTerm(n int) Term {
	if n < 0 || n > 99 {
		return TermOrdinal
	}
	const digits = "0123456789"
	return Term("ordinal-" + string([]byte{digits[n/10], digits[n%10]}))
}

// LongOrdinalTerm returns the CSL term name "long-ordinal-NN" for n (1..10).
func LongOrdinalTerm(n int) Term {
	if n < 1 || n > 10 {
		return ""
	}
	const digits = "0123456789"
	return Term("long-ordinal-" + string([]byte{digits[n/10], digits[n%10]}))
}
