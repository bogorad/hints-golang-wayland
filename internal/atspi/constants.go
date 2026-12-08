package atspi

// D-Bus interface names on the accessibility bus.
const (
	IfaceAccessible = "org.a11y.atspi.Accessible"
	IfaceComponent  = "org.a11y.atspi.Component"
	IfaceApp        = "org.a11y.atspi.Application"
	IfaceDBus       = "org.freedesktop.DBus"
	IfaceBus        = "org.a11y.Bus"
)

// Well-known paths and names.
const (
	PathBus         = "/org/a11y/bus"
	PathDesktopRoot = "/org/a11y/atspi/accessible/root"
	PathAppRoot     = "/org/a11y/atspi/accessible/root" // same path on each app name
	PathNull        = "/org/a11y/atspi/null"
	NameRegistry    = "org.a11y.atspi.Registry"
	NameDBus        = "org.freedesktop.DBus"
)

// CoordType values (AtspiCoordType). Wayland forbids screen coordinates.
const (
	CoordScreen = 0
	CoordWindow = 1
	CoordParent = 2
)

// StateType bit indices (AtspiStateType).
const (
	StateActive    = 1
	StateChecked   = 4
	StateDefunct   = 6
	StateEnabled   = 8
	StateFocused   = 12
	StateSensitive = 24
	StateShowing   = 25
	StateVisible   = 30
	StateCheckable = 40
)

// RoleType values (AtspiRole).
const (
	RoleFrame            = 23
	RoleHTMLContainer    = 25
	RoleFiller           = 20
	RoleList             = 31
	RoleMenuBar          = 34
	RolePageTabList      = 38
	RolePanel            = 39
	RoleScrollPane       = 49
	RoleTable            = 55
	RoleToolBar          = 63
	RoleParagraph        = 73
	RoleDocumentFrame    = 82
	RoleHeading          = 83
	RoleSection          = 85
	RoleDocumentWeb      = 95
	RoleGrouping         = 99
	RoleLandmark         = 110
	RoleStatic           = 116
	RoleDescriptionList  = 121
	RoleDescriptionTerm  = 122
	RoleDescriptionValue = 123
	RoleViewport         = 68
)

// IfaceAction is the AT-SPI interface of elements that can be activated.
const IfaceAction = "org.a11y.atspi.Action"

// TextLikeRoles are content roles that are usually not clickable: text runs,
// paragraphs, list items, table cells, headings, and labels. Web engines
// (WebKitGTK) mark them SHOWING and SENSITIVE, so the state filter alone keeps
// them. One of these survives only if it reports at least one action, or if a
// per-app show_roles rule names its role. Links (role 88) are not in the set.
var TextLikeRoles = map[uint32]bool{
	29:  true, // label
	32:  true, // list item
	56:  true, // table cell
	57:  true, // table column header
	58:  true, // table row header
	61:  true, // text
	73:  true, // paragraph
	81:  true, // caption
	83:  true, // heading
	90:  true, // table row
	105: true, // block quote
	109: true, // article
	116: true, // static
	122: true, // description term
	123: true, // description value
	125: true, // content deletion
	126: true, // content insertion
	127: true, // mark
}

// ExcludedRoles is the container and static-text role set dropped from hints.
var ExcludedRoles = []uint32{
	RolePanel,
	RoleSection,
	RoleHTMLContainer,
	RoleFrame,
	RoleMenuBar,
	RoleToolBar,
	RoleList,
	RolePageTabList,
	RoleDescriptionList,
	RoleScrollPane,
	RoleTable,
	RoleGrouping,
	RoleStatic,
	RoleHeading,
	RoleParagraph,
	RoleDescriptionValue,
	RoleLandmark,
	RoleFiller,
	RoleDescriptionTerm,
	RoleViewport,
	RoleDocumentFrame,
	RoleDocumentWeb,
}
