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
