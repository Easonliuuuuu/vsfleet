package vsphere

import (
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Kind names a class of inventory object. Search results and the interface's
// resource tabs are both keyed on it.
type Kind string

// Inventory kinds.
const (
	KindVM        Kind = "vm"
	KindTemplate  Kind = "template"
	KindHost      Kind = "host"
	KindCluster   Kind = "cluster"
	KindVApp      Kind = "vapp"
	KindDatastore Kind = "datastore"
	KindNetwork   Kind = "network"
	// KindResourcePool is capture-only: resource pools are persisted for
	// assessment exports, but are not a browsable inventory kind yet.
	KindResourcePool Kind = "resourcepool"
	// KindDVSwitch is capture-only: distributed switches are persisted for
	// assessment exports, but are not a browsable inventory kind yet.
	KindDVSwitch Kind = "dvswitch"
)

// AllKinds lists every browsable kind the inventory API can enumerate.
var AllKinds = []Kind{KindVM, KindTemplate, KindHost, KindCluster, KindDatastore, KindNetwork, KindVApp}

// Location says where in the world an object lives. Every domain object embeds
// it, because with several vCenters in play "which one" is part of identity.
type Location struct {
	// Context is the vsfleet context name, i.e. which vCenter.
	Context string `json:"context"`
	// Datacenter is the vSphere datacenter the object belongs to.
	Datacenter string `json:"datacenter"`
	// Path is the full inventory path, e.g. /Taipei/vm/Templates/ubuntu.
	Path string `json:"path"`
}

// Metadata source states. An object records available, unavailable, denied or
// unsupported for each source. Partial and not_applicable describe a whole
// collection: some of its objects were readable and some were not, or it held
// no objects to read. NotRecorded is what a reader reports for evidence that
// carries no status at all, such as a capture taken before metadata existed.
// Only available is complete; every other state means a predicate on that
// source cannot be decided.
const (
	MetadataAvailable     = "available"
	MetadataUnavailable   = "unavailable"
	MetadataDenied        = "denied"
	MetadataUnsupported   = "unsupported"
	MetadataPartial       = "partial"
	MetadataNotApplicable = "not_applicable"
	MetadataNotRecorded   = "not_recorded"
)

// MetadataStatus normalizes a recorded source status, mapping the empty value
// written by older captures to MetadataNotRecorded.
func MetadataStatus(status string) string {
	if status == "" {
		return MetadataNotRecorded
	}
	return status
}

// Metadata is the normalized operator-owned metadata attached to an
// inventory object. Status is kept separately for tags and custom attributes
// because vCenter installations commonly expose one source but not the other.
// An unavailable source is never equivalent to an empty source.
type Metadata struct {
	Tags                   []Tag             `json:"tags"`
	CustomAttributes       []CustomAttribute `json:"custom_attributes"`
	TagsStatus             string            `json:"tags_status"`
	TagsError              string            `json:"tags_error,omitempty"`
	CustomAttributesStatus string            `json:"custom_attributes_status"`
	CustomAttributesError  string            `json:"custom_attributes_error,omitempty"`
}

// Tag is a tag attachment with enough identity to distinguish same-named
// tags in different categories.
type Tag struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	CategoryID string `json:"category_id"`
	Category   string `json:"category"`
}

// CustomAttribute is a vSphere custom field value. Key remains stable when a
// field is renamed, so historical comparisons do not mistake a rename for a
// remove/add pair.
type CustomAttribute struct {
	Key   int32  `json:"key"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

// VM is a virtual machine or, when IsTemplate is set, a template. vSphere
// models both with the same managed object, and so does this package: the
// template views filter on IsTemplate rather than using a parallel type.
type VM struct {
	Location
	Metadata           Metadata `json:"metadata"`
	ID                 string   `json:"id"`
	InstanceUUID       string   `json:"instance_uuid,omitempty"`
	BIOSUUID           string   `json:"bios_uuid,omitempty"`
	GuestID            string   `json:"guest_id,omitempty"`
	Name               string   `json:"name"`
	PowerState         string   `json:"power_state"`
	ConnectionState    string   `json:"connection_state"`
	IsTemplate         bool     `json:"is_template"`
	CPU                int32    `json:"cpu"`
	MemoryMB           int64    `json:"memory_mb"`
	GuestOS            string   `json:"guest_os"`
	GuestState         string   `json:"guest_state"`
	ToolsState         string   `json:"tools_state"`
	ToolsStatus        string   `json:"tools_status,omitempty"`
	ToolsVersion       string   `json:"tools_version,omitempty"`
	ToolsVersionStatus string   `json:"tools_version_status,omitempty"`
	IPAddress          string   `json:"ip_address"`
	// GuestHostName is the name VMware Tools reports for the guest (the
	// "DNS Name" on the vSphere Summary tab). It is what the guest believes
	// it is called, so it is not guaranteed to resolve from anywhere else,
	// and it is empty when Tools is not running or reports something that is
	// not a plain host name — see guestHostName.
	GuestHostName string   `json:"guest_hostname,omitempty"`
	Host          string   `json:"host"`
	RuntimeHostID string   `json:"-"` // Live placement for dashboard counts, scoped to this vCenter.
	Cluster       string   `json:"cluster"`
	Folder        string   `json:"folder"`
	Datastores    []string `json:"datastores"`
	StorageGB     float64  `json:"storage_gb"`
	// ProvisionedBytes is the space the VM's files may take on its
	// datastores: committed plus uncommitted, as vCenter's storage summary
	// reports them. UnsharedBytes is the part only this VM uses. Both are nil
	// for a capture predating inventory schema 28, or when vCenter returned
	// no storage summary; readers must treat nil as "not read".
	ProvisionedBytes *int64 `json:"provisioned_bytes,omitempty"`
	UnsharedBytes    *int64 `json:"unshared_bytes,omitempty"`
	// Files is where the VM keeps its configuration, logs, snapshots and
	// suspend files; nil when they were not read.
	Files *VMFiles `json:"files,omitempty"`
	// ConsolidationNeeded reports that vCenter found disk files a snapshot
	// removal left behind; nil when it was not read.
	ConsolidationNeeded *bool `json:"consolidation_needed,omitempty"`
	// FolderID is the managed object ID of the VM's folder, empty for a VM
	// inside a vApp, whose parent is the vApp.
	FolderID string      `json:"folder_id,omitempty"`
	Settings *VMSettings `json:"settings,omitempty"`
	State    *VMState    `json:"state,omitempty"`
	// ClusterConfig is what the VM's cluster configures for it: the DRS
	// rules that name it and the HA settings that apply to it. Nil when it
	// was not read; see VMClusterConfig.
	ClusterConfig *VMClusterConfig `json:"cluster_config,omitempty"`
	Annotation    string           `json:"annotation"`
	// ConfigurationAvailable distinguishes a VM whose full configuration was
	// collected from one for which vSphere returned only summary properties.
	// Migration rules must treat false as missing evidence, not as an empty
	// configuration.
	ConfigurationAvailable bool   `json:"configuration_available,omitempty"`
	Firmware               string `json:"firmware,omitempty"`
	SecureBootEnabled      *bool  `json:"secure_boot_enabled,omitempty"`
	// HardwareVersion is the virtual hardware version vSphere reports
	// (config.version), e.g. "vmx-21". It is empty for a capture predating
	// inventory schema 23, which readers must treat as "not read".
	HardwareVersion string `json:"hardware_version,omitempty"`
	// HardwareUpgrade is the VM's scheduled hardware upgrade setting, nil
	// when vSphere reported none.
	HardwareUpgrade              *VMHardwareUpgrade    `json:"hardware_upgrade,omitempty"`
	CoresPerSocket               int32                 `json:"cores_per_socket,omitempty"`
	CPUSockets                   int32                 `json:"cpu_sockets,omitempty"`
	AutoCoresPerSocket           *bool                 `json:"auto_cores_per_socket,omitempty"`
	CPUAllocation                *VMResourceAllocation `json:"cpu_allocation,omitempty"`
	MemoryAllocation             *VMResourceAllocation `json:"memory_allocation,omitempty"`
	MemoryReservationLockedToMax *bool                 `json:"memory_reservation_locked_to_max,omitempty"`
	ManagedBy                    *VMManagedBy          `json:"managed_by,omitempty"`
	Disks                        []VMDisk              `json:"disks,omitempty"`
	NICs                         []VMNIC               `json:"nics,omitempty"`
	CDROMs                       []VMCDROM             `json:"cdroms,omitempty"`
	USBs                         []VMUSB               `json:"usbs,omitempty"`
	TPMs                         []VMTPM               `json:"tpms,omitempty"`
	PCIDevices                   []VMPCIDevice         `json:"pci_devices,omitempty"`
	Floppies                     []VMFloppy            `json:"floppies,omitempty"`
	Snapshots                    []VMSnapshot          `json:"snapshots,omitempty"`
	Partitions                   []VMPartition         `json:"partitions,omitempty"`
}

// VMFiles holds the datastore paths of a VM's files, as vSphere writes them:
// "[datastore] vm/vm.vmx" for the configuration file, and the directory
// "[datastore] vm/" for the others.
type VMFiles struct {
	VMPath            string `json:"vm_path,omitempty"`
	LogDirectory      string `json:"log_directory,omitempty"`
	SnapshotDirectory string `json:"snapshot_directory,omitempty"`
	SuspendDirectory  string `json:"suspend_directory,omitempty"`
}

// VMResourceAllocation records the VM-level CPU or memory reservation and
// limit. vSphere uses -1 for an unlimited limit; pointers preserve the
// distinction between a default that was returned and unavailable evidence.
type VMResourceAllocation struct {
	Reservation *int64 `json:"reservation,omitempty"`
	Limit       *int64 `json:"limit,omitempty"`
}

// VMManagedBy identifies the vCenter extension that owns a VM lifecycle. It
// is deliberately metadata only; vsfleet does not infer vendor support.
type VMManagedBy struct {
	ExtensionKey string `json:"extension_key,omitempty"`
	Type         string `json:"type,omitempty"`
}

// VMHardwareUpgrade is a VM's scheduled hardware upgrade
// (config.scheduledHardwareUpgradeInfo).
type VMHardwareUpgrade struct {
	// Policy is never, onSoftPowerOff or always.
	Policy string `json:"policy,omitempty"`
	// Status is the last scheduled attempt: none, pending, success or failed.
	Status string `json:"status,omitempty"`
	// TargetVersion is the hardware version the next upgrade moves to, e.g.
	// "vmx-21"; empty means the host's default.
	TargetVersion string `json:"target_version,omitempty"`
}

// VMTPM identifies a virtual TPM without persisting endorsement certificates.
type VMTPM struct {
	Key   int32  `json:"key"`
	Label string `json:"label,omitempty"`
}

// VMPCIDevice is a normalized host-device passthrough or vGPU attachment.
type VMPCIDevice struct {
	Key              int32  `json:"key"`
	Label            string `json:"label,omitempty"`
	BackingType      string `json:"backing_type,omitempty"`
	Address          string `json:"address,omitempty"`
	DeviceID         string `json:"device_id,omitempty"`
	SystemID         string `json:"system_id,omitempty"`
	VendorID         int32  `json:"vendor_id,omitempty"`
	AssignedID       string `json:"assigned_id,omitempty"`
	VGPU             string `json:"vgpu,omitempty"`
	MigrateSupported *bool  `json:"migrate_supported,omitempty"`
}

// VMFloppy is a normalized virtual floppy attachment. Its backing fields
// match CD-ROM/USB evidence so operators can see whether a legacy image or
// host device remains attached.
type VMFloppy struct {
	Key              int32  `json:"key"`
	Label            string `json:"label,omitempty"`
	Connected        *bool  `json:"connected,omitempty"`
	StartsConnected  *bool  `json:"starts_connected,omitempty"`
	BackingType      string `json:"backing_type,omitempty"`
	BackingPath      string `json:"backing_path,omitempty"`
	BackingDevice    string `json:"backing_device,omitempty"`
	BackingHost      string `json:"backing_host,omitempty"`
	BackingDatastore string `json:"backing_datastore,omitempty"`
	BackingObjectID  string `json:"backing_object_id,omitempty"`
	UseAutoDetect    *bool  `json:"use_auto_detect,omitempty"`
	Controller       string `json:"controller,omitempty"`
	ControllerLabel  string `json:"controller_label,omitempty"`
	UnitNumber       *int32 `json:"unit_number,omitempty"`
}

// VMPartition is one guest filesystem as VMware Tools reports it, which is
// the only source for it: vSphere knows how large a virtual disk is, but only
// the guest knows how much of it is used. A VM with no running Tools reports
// no partitions at all, so an empty slice is missing evidence rather than a
// machine with no filesystems — CapacityBytes of zero would be a lie, where
// absence is not. Callers distinguish the two through the run's collection
// status, not by counting rows.
type VMPartition struct {
	Path string `json:"path"`
	// DiskKeys names the virtual disks backing this filesystem, joining to
	// VMDisk.Key. VMware Tools reports the mapping only on vSphere 7.0 and
	// later, and a volume spanning several disks names each of them, so both
	// none and many are ordinary. Absence is not disk key zero, which is a
	// device a VM could really have.
	DiskKeys       []int32 `json:"disk_keys,omitempty"`
	CapacityBytes  int64   `json:"capacity_bytes"`
	FreeBytes      int64   `json:"free_bytes"`
	FilesystemType string  `json:"filesystem_type,omitempty"`
}

// UsedBytes is what the guest has consumed on this filesystem. vSphere
// reports capacity and free space, never used, and a guest that reports free
// space larger than capacity would otherwise produce a negative number.
func (p VMPartition) UsedBytes() int64 {
	if used := p.CapacityBytes - p.FreeBytes; used > 0 {
		return used
	}
	return 0
}

// VMDisk is one virtual disk from a VM's hardware configuration. Optional
// values remain nil when vSphere does not expose them for a backing type.
type VMDisk struct {
	Key             int32  `json:"key"`
	Label           string `json:"label"`
	CapacityBytes   int64  `json:"capacity_bytes"`
	UUID            string `json:"uuid,omitempty"`
	BackingType     string `json:"backing_type,omitempty"`
	BackingPath     string `json:"backing_path,omitempty"`
	Raw             bool   `json:"raw"`
	DiskMode        string `json:"disk_mode,omitempty"`
	Sharing         string `json:"sharing,omitempty"`
	ThinProvisioned *bool  `json:"thin_provisioned,omitempty"`
	EagerlyScrub    *bool  `json:"eagerly_scrub,omitempty"`
	Split           *bool  `json:"split,omitempty"`
	WriteThrough    *bool  `json:"write_through,omitempty"`
	SharesLevel     string `json:"shares_level,omitempty"`
	Shares          *int32 `json:"shares,omitempty"`
	Reservation     *int32 `json:"reservation,omitempty"`
	Limit           *int64 `json:"limit,omitempty"`
	Controller      string `json:"controller,omitempty"`
	ControllerLabel string `json:"controller_label,omitempty"`
	// ControllerUnitNumber is the SCSI controller's own unit number on its
	// bus, usually 7. It is nil for other controller types and for captures
	// predating inventory schema 24.
	ControllerUnitNumber *int32 `json:"controller_unit_number,omitempty"`
	UnitNumber           *int32 `json:"unit_number,omitempty"`
	SharedBus            string `json:"shared_bus,omitempty"`
	RawLUNID             string `json:"raw_lun_id,omitempty"`
	RawCompatibilityMode string `json:"raw_compatibility_mode,omitempty"`
}

// VMNIC is one virtual ethernet adapter and its guest-reported network data.
// UPTCompatible is the VMXNET3 UPT capability flag reported by vSphere; it is
// not evidence of a host-device binding. See VMPCIDevice for passthrough
// evidence. NetworkID is retained for joins when a display name is unavailable.
// NetworkMissing is set when the capture confirmed with vCenter that the
// network NetworkID names no longer exists: a dangling backing left behind by
// a deleted port group, not one the account cannot see.
type VMNIC struct {
	Key             int32    `json:"key"`
	Label           string   `json:"label"`
	Adapter         string   `json:"adapter,omitempty"`
	Network         string   `json:"network,omitempty"`
	NetworkID       string   `json:"network_id,omitempty"`
	SwitchID        string   `json:"switch_id,omitempty"`
	MACAddress      string   `json:"mac_address,omitempty"`
	MACAddressType  string   `json:"mac_address_type,omitempty"`
	Connected       *bool    `json:"connected,omitempty"`
	StartsConnected *bool    `json:"starts_connected,omitempty"`
	UPTCompatible   *bool    `json:"upt_compatibility_enabled,omitempty"`
	IPv4            []string `json:"ipv4,omitempty"`
	IPv6            []string `json:"ipv6,omitempty"`
	NetworkMissing  bool     `json:"network_missing,omitempty"`
}

// VMCDROM is one virtual CD-ROM from a VM's hardware configuration. The
// connection flags are pointers because vSphere omits connectable state for
// devices where it cannot report a current state (for example, a powered-off
// VM); nil is therefore different from a known disconnected device.
type VMCDROM struct {
	Key   int32  `json:"key"`
	Label string `json:"label"`
	// Summary is vSphere's description of the drive and its backing, e.g.
	// ISO [datastore1] iso/x.iso; empty before inventory schema 31.
	Summary          string `json:"summary,omitempty"`
	Connected        *bool  `json:"connected,omitempty"`
	StartsConnected  *bool  `json:"starts_connected,omitempty"`
	BackingType      string `json:"backing_type,omitempty"`
	BackingPath      string `json:"backing_path,omitempty"`
	BackingDevice    string `json:"backing_device,omitempty"`
	BackingHost      string `json:"backing_host,omitempty"`
	BackingDatastore string `json:"backing_datastore,omitempty"`
	BackingObjectID  string `json:"backing_object_id,omitempty"`
	UseAutoDetect    *bool  `json:"use_auto_detect,omitempty"`
	Controller       string `json:"controller,omitempty"`
	ControllerLabel  string `json:"controller_label,omitempty"`
	UnitNumber       *int32 `json:"unit_number,omitempty"`
}

// VMUSB is one attached virtual USB device. USB controllers are intentionally
// not represented here: they are infrastructure for USB attachments, not
// devices an operator can accidentally leave connected to a guest.
type VMUSB struct {
	Key   int32  `json:"key"`
	Label string `json:"label"`
	// Summary is vSphere's description of the device and its backing;
	// empty before inventory schema 31.
	Summary          string   `json:"summary,omitempty"`
	Connected        *bool    `json:"connected,omitempty"`
	Vendor           int32    `json:"vendor,omitempty"`
	Product          int32    `json:"product,omitempty"`
	Family           []string `json:"family,omitempty"`
	Speed            []string `json:"speed,omitempty"`
	BackingType      string   `json:"backing_type,omitempty"`
	BackingPath      string   `json:"backing_path,omitempty"`
	BackingDevice    string   `json:"backing_device,omitempty"`
	BackingHost      string   `json:"backing_host,omitempty"`
	BackingDatastore string   `json:"backing_datastore,omitempty"`
	BackingObjectID  string   `json:"backing_object_id,omitempty"`
	UseAutoDetect    *bool    `json:"use_auto_detect,omitempty"`
	Controller       string   `json:"controller,omitempty"`
	ControllerLabel  string   `json:"controller_label,omitempty"`
	UnitNumber       *int32   `json:"unit_number,omitempty"`
	// The settings of the device's USB controller: whether it connects new
	// devices automatically, whether a USB 2.0 controller has EHCI enabled
	// (nil for a USB 3 controller, which has no such setting), and its bus.
	// All are nil before inventory schema 32.
	AutoConnect *bool  `json:"auto_connect,omitempty"`
	EHCIEnabled *bool  `json:"ehci_enabled,omitempty"`
	BusNumber   *int32 `json:"bus_number,omitempty"`
}

// VMSnapshot is one read-only entry in a VM snapshot tree.
type VMSnapshot struct {
	// ID is vCenter's snapshot moref, or, for a snapshot read from an
	// RVTools workbook, an identity made up from ImportedSnapshotIDPrefix,
	// name and creation time.
	ID          string    `json:"id"`
	NumericID   int32     `json:"numeric_id"`
	ParentID    string    `json:"parent_id,omitempty"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	CreateTime  time.Time `json:"create_time"`
	PowerState  string    `json:"power_state"`
	Quiesced    bool      `json:"quiesced"`
	Current     bool      `json:"current"`
	// Filename is the snapshot's state file (.vmsn) and DataBytes its size.
	// TotalBytes is the size of the disk files the snapshot froze: the
	// newest link of each disk chain when it was taken, as RVTools counts
	// it. All three are unset before inventory schema 32.
	Filename   string `json:"filename,omitempty"`
	DataBytes  *int64 `json:"data_bytes,omitempty"`
	TotalBytes *int64 `json:"total_bytes,omitempty"`
}

// ImportedSnapshotIDPrefix starts the ID of a snapshot read from an RVTools
// workbook, which carries no snapshot moref.
const ImportedSnapshotIDPrefix = "import:"

// Imported reports whether the snapshot's ID was made up by an import.
func (s VMSnapshot) Imported() bool { return strings.HasPrefix(s.ID, ImportedSnapshotIDPrefix) }

// Host is an ESXi host.
type Host struct {
	Location
	Metadata        Metadata `json:"metadata"`
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Cluster         string   `json:"cluster"`
	PowerState      string   `json:"power_state"`
	ConnectionState string   `json:"connection_state"`
	InMaintenance   bool     `json:"in_maintenance"`
	Vendor          string   `json:"vendor"`
	Model           string   `json:"model"`
	Version         string   `json:"version"`
	Build           string   `json:"build"`
	CPUCores        int32    `json:"cpu_cores"`
	CPUThreads      int32    `json:"cpu_threads"`
	CPUMHz          int32    `json:"cpu_mhz"`
	TotalCPUMHz     int64    `json:"total_cpu_mhz"`
	MemoryMB        int64    `json:"memory_mb"`
	CPUUsageMHz     int64    `json:"cpu_usage_mhz"`
	MemoryUsageMB   int64    `json:"memory_usage_mb"`
	VMCount         int      `json:"vm_count"`
	// Datastores are the datastores mounted on the host, by name.
	Datastores []string        `json:"datastores,omitempty"`
	HBAs       []HostHBA       `json:"hbas,omitempty"`
	NICs       []HostNIC       `json:"nics,omitempty"`
	VSwitches  []HostVSwitch   `json:"vswitches,omitempty"`
	PortGroups []HostPortGroup `json:"port_groups,omitempty"`
	VMKs       []HostVMKernel  `json:"vmks,omitempty"`
	// ProxySwitches are the host's memberships in distributed switches: which
	// physical NIC backs each of a switch's uplinks on this host.
	ProxySwitches []HostProxySwitch `json:"proxy_switches,omitempty"`
	Multipaths    []HostMultipath   `json:"multipaths,omitempty"`
	// Details is the host's hardware, time, name service, vMotion and
	// certificate configuration, nil when it was not read.
	Details *HostDetails `json:"details,omitempty"`
}

// HostDetails is what vHost reports about a host beyond its capacity. An
// empty string or nil field means vSphere did not report it.
type HostDetails struct {
	// ProductName is the full product name, for example
	// "VMware ESXi 8.0.3 build-24784735".
	ProductName string `json:"product_name,omitempty"`
	CPUModel    string `json:"cpu_model,omitempty"`
	// CPUPackages is the number of physical CPU sockets.
	CPUPackages int32 `json:"cpu_packages,omitempty"`
	// HTAvailable and HTActive report whether the CPUs support
	// hyperthreading and whether it is in use.
	HTAvailable    *bool `json:"ht_available,omitempty"`
	HTActive       *bool `json:"ht_active,omitempty"`
	VMotion        *bool `json:"vmotion,omitempty"`
	StorageVMotion *bool `json:"storage_vmotion,omitempty"`
	// CurrentEVC and MaxEVC are EVC mode keys, for example intel-broadwell.
	CurrentEVC   string     `json:"current_evc,omitempty"`
	MaxEVC       string     `json:"max_evc,omitempty"`
	BootTime     *time.Time `json:"boot_time,omitempty"`
	SerialNumber string     `json:"serial_number,omitempty"`
	// UUID is the hardware BIOS UUID.
	UUID         string     `json:"uuid,omitempty"`
	BIOSVendor   string     `json:"bios_vendor,omitempty"`
	BIOSVersion  string     `json:"bios_version,omitempty"`
	BIOSDate     *time.Time `json:"bios_date,omitempty"`
	DNSServers   []string   `json:"dns_servers,omitempty"`
	DNSDHCP      *bool      `json:"dns_dhcp,omitempty"`
	Domain       string     `json:"domain,omitempty"`
	NTPServers   []string   `json:"ntp_servers,omitempty"`
	NTPDRunning  *bool      `json:"ntpd_running,omitempty"`
	TimeZone     string     `json:"time_zone,omitempty"`
	TimeZoneName string     `json:"time_zone_name,omitempty"`
	// GMTOffset is the time zone's current offset from UTC in seconds.
	GMTOffset   *int32           `json:"gmt_offset,omitempty"`
	Certificate *HostCertificate `json:"certificate,omitempty"`
	// ConfigStatus is the host's configuration health, gray, green, yellow
	// or red. InQuarantine reports whether Proactive HA put it in quarantine.
	ConfigStatus string `json:"config_status,omitempty"`
	InQuarantine *bool  `json:"in_quarantine,omitempty"`
	// MemoryTiering is the memory tiering type, for example noTiering.
	// vCenter before 7.0 Update 3 does not report it.
	MemoryTiering string `json:"memory_tiering,omitempty"`
	// ATSHeartbeat and ATSLocking are the VMFS3.UseATSForHBOnVMFS5 and
	// VMFS3.HardwareAcceleratedLocking advanced settings: 1 enabled, 0 not.
	ATSHeartbeat *int64 `json:"ats_heartbeat,omitempty"`
	ATSLocking   *int64 `json:"ats_locking,omitempty"`
	// CPUPowerPolicy and CPUPowerSupport are the hardware CPU power
	// management policy and support; HostPowerPolicy is the host power
	// policy's short name, for example dynamic.
	CPUPowerPolicy  string `json:"cpu_power_policy,omitempty"`
	CPUPowerSupport string `json:"cpu_power_support,omitempty"`
	HostPowerPolicy string `json:"host_power_policy,omitempty"`
	// DomainList is the Windows domains available for user searches;
	// SearchDomains the DNS search domains, in order of preference.
	DomainList    []string `json:"domain_list,omitempty"`
	SearchDomains []string `json:"search_domains,omitempty"`
	ServiceTag    string   `json:"service_tag,omitempty"`
	// OEMString is the OEM specific strings, joined with ", ".
	OEMString string `json:"oem_string,omitempty"`
	// Gateway and IPv6Gateway are the default TCP/IP stack's default
	// gateways, which vSC_VMK lists on every VMkernel adapter.
	Gateway     string `json:"gateway,omitempty"`
	IPv6Gateway string `json:"ipv6_gateway,omitempty"`
}

// HostCertificate is the host's SSL certificate, without its key material.
type HostCertificate struct {
	Issuer    string    `json:"issuer"`
	Subject   string    `json:"subject"`
	NotBefore time.Time `json:"not_before"`
	NotAfter  time.Time `json:"not_after"`
}

// TotalCPU returns the host's total CPU capacity in MHz.
func (h Host) TotalCPU() int64 {
	if h.TotalCPUMHz > 0 {
		return h.TotalCPUMHz
	}
	if h.CPUCores > 0 && h.CPUMHz > 0 {
		return int64(h.CPUCores) * int64(h.CPUMHz)
	}
	return int64(h.CPUMHz)
}

// HostHBA is a normalized host bus adapter. WWNs are pointers because a
// transport can report a real zero value differently from an omitted one.
type HostHBA struct {
	Key             string `json:"key,omitempty"`
	Device          string `json:"device"`
	Bus             int32  `json:"bus"`
	Status          string `json:"status"`
	Model           string `json:"model"`
	Driver          string `json:"driver,omitempty"`
	PCI             string `json:"pci,omitempty"`
	StorageProtocol string `json:"storage_protocol,omitempty"`
	Type            string `json:"type"`
	WWNN            *int64 `json:"wwnn,omitempty"`
	WWPN            *int64 `json:"wwpn,omitempty"`
	IScsiName       string `json:"iscsi_name,omitempty"`
	IScsiAlias      string `json:"iscsi_alias,omitempty"`
}

// HostNIC is one physical NIC from a host's network configuration.
type HostNIC struct {
	Key         string `json:"key,omitempty"`
	Device      string `json:"device"`
	PCI         string `json:"pci,omitempty"`
	Driver      string `json:"driver,omitempty"`
	MAC         string `json:"mac,omitempty"`
	LinkSpeedMB *int32 `json:"link_speed_mb,omitempty"`
	Duplex      *bool  `json:"duplex,omitempty"`
	WakeOnLAN   bool   `json:"wake_on_lan"`
	// Switch is the standard or distributed switch the NIC is an uplink of;
	// Uplink names the distributed switch's uplink it fills.
	Switch string `json:"switch,omitempty"`
	Uplink string `json:"uplink,omitempty"`
}

// HostVSwitch is one standard virtual switch and its effective security
// policy. Distributed switches are represented by the sibling DVSwitch type.
type HostVSwitch struct {
	Key             string   `json:"key,omitempty"`
	Name            string   `json:"name"`
	NumPorts        int32    `json:"num_ports"`
	FreePorts       int32    `json:"free_ports"`
	MTU             int32    `json:"mtu"`
	Uplinks         []string `json:"uplinks,omitempty"`
	Promiscuous     *bool    `json:"promiscuous,omitempty"`
	MACChanges      *bool    `json:"mac_changes,omitempty"`
	ForgedTransmits *bool    `json:"forged_transmits,omitempty"`
	TrafficShaping  *bool    `json:"traffic_shaping,omitempty"`
	HostNICPolicy
}

// HostPortGroup is one standard-switch port group and its effective policy.
type HostPortGroup struct {
	Key             string `json:"key,omitempty"`
	Name            string `json:"name"`
	Switch          string `json:"switch"`
	VLAN            int32  `json:"vlan"`
	Promiscuous     *bool  `json:"promiscuous,omitempty"`
	MACChanges      *bool  `json:"mac_changes,omitempty"`
	ForgedTransmits *bool  `json:"forged_transmits,omitempty"`
	TrafficShaping  *bool  `json:"traffic_shaping,omitempty"`
	HostNICPolicy
}

// HostNICPolicy is a standard switch's or port group's NIC teaming, offload
// and traffic shaping settings; a port group's are the computed ones, after
// its switch's are inherited. Bandwidths are in Kbit/s and the burst size in
// KB, as the vSphere Client shows them; vSphere reports none until shaping
// is configured, which is recorded as 0. Every field is nil for a capture
// predating inventory schema 36.
type HostNICPolicy struct {
	TeamingPolicy      string `json:"teaming_policy,omitempty"`
	ReversePolicy      *bool  `json:"reverse_policy,omitempty"`
	NotifySwitches     *bool  `json:"notify_switches,omitempty"`
	Failback           *bool  `json:"failback,omitempty"`
	ShapingAverageKbps *int64 `json:"shaping_average_kbps,omitempty"`
	ShapingPeakKbps    *int64 `json:"shaping_peak_kbps,omitempty"`
	ShapingBurstKB     *int64 `json:"shaping_burst_kb,omitempty"`
	ChecksumOffload    *bool  `json:"checksum_offload,omitempty"`
	TCPSegmentation    *bool  `json:"tcp_segmentation,omitempty"`
	ZeroCopyTransmit   *bool  `json:"zero_copy_transmit,omitempty"`
}

// DVSTrafficShaping is a distributed port policy's ingress and egress
// traffic shaping, in the units HostNICPolicy uses. The bandwidths and burst
// sizes are nil for a capture predating inventory schema 36.
type DVSTrafficShaping struct {
	IngressShaping     *bool  `json:"ingress_shaping,omitempty"`
	IngressAverageKbps *int64 `json:"ingress_average_kbps,omitempty"`
	IngressPeakKbps    *int64 `json:"ingress_peak_kbps,omitempty"`
	IngressBurstKB     *int64 `json:"ingress_burst_kb,omitempty"`
	EgressShaping      *bool  `json:"egress_shaping,omitempty"`
	EgressAverageKbps  *int64 `json:"egress_average_kbps,omitempty"`
	EgressPeakKbps     *int64 `json:"egress_peak_kbps,omitempty"`
	EgressBurstKB      *int64 `json:"egress_burst_kb,omitempty"`
}

// DVSLACPGroup is one link aggregation group of a distributed switch.
type DVSLACPGroup struct {
	Name                 string `json:"name"`
	Mode                 string `json:"mode,omitempty"`
	LoadBalanceAlgorithm string `json:"load_balance_algorithm,omitempty"`
}

// DVSFailureCriteria is how a distributed port group's teaming detects a
// failed uplink. SpeedMbps and ErrorPercent are 0 when vSphere reports none.
type DVSFailureCriteria struct {
	CheckSpeed        string `json:"check_speed,omitempty"`
	SpeedMbps         int32  `json:"speed_mbps"`
	CheckDuplex       bool   `json:"check_duplex"`
	FullDuplex        bool   `json:"full_duplex"`
	CheckErrorPercent bool   `json:"check_error_percent"`
	ErrorPercent      int32  `json:"error_percent"`
	CheckBeacon       bool   `json:"check_beacon"`
}

// DVPortGroupOverrides are the per-port overrides a distributed port group
// allows, and whether a port's settings reset when it disconnects.
type DVPortGroupOverrides struct {
	Blocked                     bool `json:"blocked"`
	Shaping                     bool `json:"shaping"`
	VendorConfig                bool `json:"vendor_config"`
	SecurityPolicy              bool `json:"security_policy"`
	UplinkTeaming               bool `json:"uplink_teaming"`
	VLAN                        bool `json:"vlan"`
	LivePortMoving              bool `json:"live_port_moving"`
	PortConfigResetAtDisconnect bool `json:"port_config_reset_at_disconnect"`
}

// DVSwitch is a distributed virtual switch and its configuration-derived
// port-group inventory. Runtime per-port state is intentionally not included:
// collecting it requires a mutating-capable govmomi package and is outside
// this read-only profile.
type DVSwitch struct {
	Location
	Metadata               Metadata      `json:"metadata"`
	ID                     string        `json:"id"`
	Name                   string        `json:"name"`
	UUID                   string        `json:"uuid,omitempty"`
	Vendor                 string        `json:"vendor,omitempty"`
	Version                string        `json:"version,omitempty"`
	Description            string        `json:"description,omitempty"`
	Contact                string        `json:"contact,omitempty"`
	ContactDetail          string        `json:"contact_detail,omitempty"`
	NumPorts               int32         `json:"num_ports"`
	MaxPorts               int32         `json:"max_ports"`
	MaxMTU                 int32         `json:"max_mtu"`
	Hosts                  []string      `json:"hosts,omitempty"`
	UplinkPorts            []string      `json:"uplink_ports,omitempty"`
	LinkDiscoveryProtocol  string        `json:"link_discovery_protocol,omitempty"`
	LinkDiscoveryOperation string        `json:"link_discovery_operation,omitempty"`
	LACPVersion            string        `json:"lacp_version,omitempty"`
	PortGroups             []DVPortGroup `json:"port_groups,omitempty"`
	// ProductName is the switch's product name, "DVS" for a vSphere
	// Distributed Switch. VMCount counts the VMs connected to the switch, and
	// DVSTrafficShaping is the shaping its ports default to. These fields are
	// empty for a capture predating inventory schema 36.
	ProductName string         `json:"product_name,omitempty"`
	Created     *time.Time     `json:"created,omitempty"`
	VMCount     *int           `json:"vm_count,omitempty"`
	LACPGroups  []DVSLACPGroup `json:"lacp_groups,omitempty"`
	DVSTrafficShaping
}

// DVPortGroup is one distributed port group and its effective default port
// policy. It is not one runtime distributed port.
type DVPortGroup struct {
	ID                string   `json:"id"`
	Key               string   `json:"key"`
	Name              string   `json:"name"`
	Switch            string   `json:"switch"`
	Type              string   `json:"type,omitempty"`
	BackingType       string   `json:"backing_type,omitempty"`
	NumPorts          int32    `json:"num_ports"`
	VLAN              string   `json:"vlan,omitempty"`
	Uplink            bool     `json:"uplink"`
	Promiscuous       *bool    `json:"promiscuous,omitempty"`
	MACChanges        *bool    `json:"mac_changes,omitempty"`
	ForgedTransmits   *bool    `json:"forged_transmits,omitempty"`
	TeamingPolicy     string   `json:"teaming_policy,omitempty"`
	NotifySwitches    *bool    `json:"notify_switches,omitempty"`
	Failback          *bool    `json:"failback,omitempty"`
	Blocked           *bool    `json:"blocked,omitempty"`
	AutoExpand        *bool    `json:"auto_expand,omitempty"`
	ActiveUplinks     []string `json:"active_uplinks,omitempty"`
	StandbyUplinks    []string `json:"standby_uplinks,omitempty"`
	LogicalSwitchUUID string   `json:"logical_switch_uuid,omitempty"`
	SegmentID         string   `json:"segment_id,omitempty"`
	DVSTrafficShaping
	// ReversePolicy, FailureCriteria and Overrides are nil for a capture
	// predating inventory schema 36. FailureCriteria is also nil when the
	// port group reports no teaming policy.
	ReversePolicy   *bool                 `json:"reverse_policy,omitempty"`
	FailureCriteria *DVSFailureCriteria   `json:"failure_criteria,omitempty"`
	Overrides       *DVPortGroupOverrides `json:"overrides,omitempty"`
}

// HostProxySwitch is one host's membership in a distributed switch. Uplinks
// lists every uplink the switch defines on the host, in the switch's order,
// whether or not a physical NIC is assigned to it.
type HostProxySwitch struct {
	Key        string            `json:"key,omitempty"`
	Switch     string            `json:"switch"`
	SwitchUUID string            `json:"switch_uuid,omitempty"`
	MTU        int32             `json:"mtu,omitempty"`
	Uplinks    []HostProxyUplink `json:"uplinks,omitempty"`
}

// HostProxyUplink is one distributed-switch uplink on one host. NIC is the
// physical NIC device behind it, empty when none is assigned.
type HostProxyUplink struct {
	Name string `json:"name"`
	NIC  string `json:"nic,omitempty"`
}

// HostVMKernel is one host VMkernel adapter, including whether it came from
// the legacy service-console collection.
type HostVMKernel struct {
	Key       string `json:"key,omitempty"`
	Device    string `json:"device"`
	PortGroup string `json:"port_group,omitempty"`
	// DVSwitchUUID and DVPortGroupKey identify the distributed port group an
	// adapter is connected to. PortGroup is empty for those adapters: it only
	// names standard-switch port groups.
	DVSwitchUUID   string `json:"dv_switch_uuid,omitempty"`
	DVPortGroupKey string `json:"dv_portgroup_key,omitempty"`
	MAC            string `json:"mac,omitempty"`
	MTU            int32  `json:"mtu"`
	TSO            *bool  `json:"tso,omitempty"`
	Netstack       string `json:"netstack,omitempty"`
	DHCP           *bool  `json:"dhcp,omitempty"`
	IP             string `json:"ip,omitempty"`
	SubnetMask     string `json:"subnet_mask,omitempty"`
	// IPv6 lists the adapter's IPv6 addresses with their prefix length,
	// "fe80::250:56ff:fe6a:1/64", link-local ones included.
	IPv6           []string `json:"ipv6,omitempty"`
	ServiceConsole bool     `json:"service_console"`
}

// HostMultipath is one host/LUN aggregate: the path counts, and since
// inventory schema 35 the LUN's identity and each path (see
// HostMultipathLUN). A path is a column pair on the LUN's row, never a row
// of its own, keeping exports bounded on large SANs.
type HostMultipath struct {
	Key          string `json:"key,omitempty"`
	LUN          string `json:"lun"`
	DevicePath   string `json:"device_path,omitempty"`
	Policy       string `json:"policy,omitempty"`
	LocalDisk    *bool  `json:"local_disk,omitempty"`
	PathCount    int    `json:"path_count"`
	Active       int    `json:"active"`
	Standby      int    `json:"standby"`
	Dead         int    `json:"dead"`
	Disabled     int    `json:"disabled"`
	WorkingPaths int    `json:"working_paths"`
	// Device is nil for a capture predating inventory schema 35.
	Device *HostMultipathLUN `json:"device,omitempty"`
}

// CanonicalName is the LUN's canonical name, which datastore extents name it
// by: recorded since inventory schema 35, and the last element of its device
// path before that. It is empty when neither was recorded.
func (mp HostMultipath) CanonicalName() string {
	if mp.Device != nil && mp.Device.CanonicalName != "" {
		return mp.Device.CanonicalName
	}
	if mp.DevicePath == "" {
		return ""
	}
	return path.Base(mp.DevicePath)
}

// Cluster is a compute cluster. Standalone hosts appear as a ComputeResource
// in vSphere and are reported here with Standalone set.
type Cluster struct {
	Location
	Metadata      Metadata `json:"metadata"`
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Standalone    bool     `json:"standalone"`
	Hosts         int      `json:"hosts"`
	EffectiveHost int      `json:"effective_hosts"`
	CPUCores      int32    `json:"cpu_cores"`
	TotalCPUMHz   int64    `json:"total_cpu_mhz"`
	TotalMemoryMB int64    `json:"total_memory_mb"`
	DRSEnabled    bool     `json:"drs_enabled"`
	HAEnabled     bool     `json:"ha_enabled"`
	// OverallStatus is vSphere's own colour for the cluster (green, yellow,
	// red or gray), and ConfigIssues the messages behind a yellow or red one.
	OverallStatus string   `json:"overall_status,omitempty"`
	ConfigIssues  []string `json:"config_issues,omitempty"`
	// Alarms are the alarms triggered on the cluster and everything inside
	// it, worst first: vSphere propagates a host's or VM's triggered alarm up
	// to its cluster. AlarmsRead reports whether the list is complete: it is
	// false when alarms were not read, and when the account cannot see every
	// member host, since vCenter leaves out alarms on objects it hides.
	// Without it an empty list is missing evidence, not "none".
	AlarmsRead bool    `json:"alarms_read,omitempty"`
	Alarms     []Alarm `json:"alarms,omitempty"`
	// EffectiveCPUMHz and EffectiveMemoryMB are what the cluster can hand to
	// VMs: the total less hosts in maintenance or not responding and less the
	// virtualization overhead. Zero means the server did not report them.
	EffectiveCPUMHz   int64 `json:"effective_cpu_mhz,omitempty"`
	EffectiveMemoryMB int64 `json:"effective_memory_mb,omitempty"`
	// EVCMode is the current Enhanced vMotion Compatibility baseline; empty
	// means EVC is off.
	EVCMode string `json:"evc_mode,omitempty"`
	// DRSBehavior is DRS's default automation level: manual,
	// partiallyAutomated or fullyAutomated.
	DRSBehavior string `json:"drs_behavior,omitempty"`
	// DRSScore is the cluster's DRS score in percent, reported by vSphere 7.0
	// and later; zero means not reported.
	DRSScore int32 `json:"drs_score,omitempty"`
	// HA is the vSphere HA configuration and failover state, nil when it was
	// not read or the compute resource is a standalone host.
	HA *ClusterHA `json:"ha,omitempty"`
	// ConfigStatus is vSphere's configuration status colour: green, yellow,
	// red or gray. Empty means not read.
	ConfigStatus string `json:"config_status,omitempty"`
	// CPUThreads is the hardware threads across the member hosts, and
	// VMotions the vMotions the cluster has completed, both from the
	// compute resource summary. Nil means not read.
	CPUThreads *int32 `json:"cpu_threads,omitempty"`
	VMotions   *int32 `json:"vmotions,omitempty"`
	// Settings is the cluster's HA, DRS and DPM configuration, nil when it
	// was not read or the compute resource is a standalone host.
	Settings *ClusterSettings `json:"settings,omitempty"`
}

// ClusterSettings is how a cluster's HA, DRS and DPM are configured, read
// whether or not each feature is turned on: vSphere keeps the settings of a
// disabled feature, and they take effect as soon as it is enabled. Unlike
// ClusterHA it holds configuration only, never failover state.
type ClusterSettings struct {
	// FailoverLevel is the host failures HA is configured to tolerate.
	FailoverLevel int32 `json:"failover_level"`
	// AdmissionControl defaults to on when the server omits it, as the
	// vSphere API documents.
	AdmissionControl bool `json:"admission_control"`
	// HostMonitoring is enabled or disabled, and VMMonitoring one of
	// vmMonitoringDisabled, vmMonitoringOnly or vmAndAppMonitoring.
	HostMonitoring string `json:"host_monitoring,omitempty"`
	VMMonitoring   string `json:"vm_monitoring,omitempty"`
	// HeartbeatDatastorePolicy is how HA picks heartbeat datastores, for
	// example allFeasibleDsWithUserPreference.
	HeartbeatDatastorePolicy string `json:"heartbeat_datastore_policy,omitempty"`
	// IsolationResponse and RestartPriority are the cluster's default VM
	// settings: what an isolated host does with its VMs, and the order HA
	// restarts them in.
	IsolationResponse string `json:"isolation_response,omitempty"`
	RestartPriority   string `json:"restart_priority,omitempty"`
	// VMTools is the cluster's default VM monitoring sensitivity, nil when
	// vSphere omits it.
	VMTools *ClusterVMToolsMonitoring `json:"vm_tools,omitempty"`
	// DRSVMotionRate is the DRS migration threshold, 1 to 5; zero means not
	// reported.
	DRSVMotionRate int32 `json:"drs_vmotion_rate,omitempty"`
	DPMEnabled     bool  `json:"dpm_enabled"`
	// DPMBehavior is manual or automated, and DPMHostPowerActionRate the DPM
	// threshold, 1 to 5; zero means not reported.
	DPMBehavior            string `json:"dpm_behavior,omitempty"`
	DPMHostPowerActionRate int32  `json:"dpm_host_power_action_rate,omitempty"`
}

// ClusterVMToolsMonitoring is HA's VM monitoring sensitivity: how long a VM
// must miss VMware Tools heartbeats before HA resets it, and how often.
type ClusterVMToolsMonitoring struct {
	// ClusterSettings reports whether VMs use the cluster's settings rather
	// than their own; nil means vSphere omitted it.
	ClusterSettings *bool `json:"cluster_settings,omitempty"`
	// MaxFailures resets are allowed within MaxFailureWindow seconds (-1 is
	// no window). FailureInterval is the seconds without a heartbeat that
	// count as a failure, and MinUpTime the seconds after a power-on before
	// monitoring starts.
	MaxFailures      int32 `json:"max_failures"`
	MaxFailureWindow int32 `json:"max_failure_window"`
	FailureInterval  int32 `json:"failure_interval"`
	MinUpTime        int32 `json:"min_up_time"`
}

// Alarm is one triggered alarm: what fired, how bad it is and where.
type Alarm struct {
	Name string `json:"name"`
	// Status is the alarm's colour: red is critical, yellow a warning.
	Status string `json:"status"`
	// Entity names the object the alarm fired on and EntityType its managed
	// object type (HostSystem, VirtualMachine, ClusterComputeResource, ...).
	Entity       string `json:"entity,omitempty"`
	EntityType   string `json:"entity_type,omitempty"`
	Acknowledged bool   `json:"acknowledged,omitempty"`
}

// Admission control policies a cluster's HA configuration can use.
const (
	HAPolicyHostFailures  = "hostFailures"
	HAPolicyResources     = "resourcePercent"
	HAPolicyFailoverHosts = "failoverHosts"
)

// ClusterHA is how a cluster's vSphere HA is configured and how much
// failover capacity it has right now.
type ClusterHA struct {
	HostMonitoring string `json:"host_monitoring,omitempty"`
	VMMonitoring   string `json:"vm_monitoring,omitempty"`
	// AdmissionControl reports whether HA refuses power-ons that would eat
	// into failover capacity.
	AdmissionControl bool `json:"admission_control"`
	// Policy is one of the HAPolicy constants, or empty when unknown.
	Policy string `json:"policy,omitempty"`
	// FailoverLevel is the number of host failures the policy is configured
	// to tolerate, and CurrentFailoverLevel how many the cluster can tolerate
	// now, both under the host-failures policy.
	FailoverLevel        int32 `json:"failover_level,omitempty"`
	CurrentFailoverLevel int32 `json:"current_failover_level,omitempty"`
	// The resource-percent policy reserves CPUReservePct and MemReservePct
	// of the cluster for failover; CPUFailoverPct and MemFailoverPct are the
	// shares currently free for it.
	CPUReservePct  int32 `json:"cpu_reserve_pct,omitempty"`
	MemReservePct  int32 `json:"mem_reserve_pct,omitempty"`
	CPUFailoverPct int32 `json:"cpu_failover_pct,omitempty"`
	MemFailoverPct int32 `json:"mem_failover_pct,omitempty"`
	// FailoverHosts are the hosts dedicated to failover under that policy.
	FailoverHosts []string `json:"failover_hosts,omitempty"`
}

// ResourcePool is a vSphere resource-pool configuration record. It is
// persisted for assessment exports, but intentionally is not part of the
// browsable inventory vocabulary in AllKinds.
type ResourcePool struct {
	Location
	Metadata     Metadata `json:"metadata"`
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Root         bool     `json:"root"`
	Parent       string   `json:"parent"`
	Owner        string   `json:"owner"`
	Status       string   `json:"status"`
	ConfigStatus string   `json:"config_status"`
	VMRefs       []string `json:"vm_refs"`
	ResourceAllocation
}

// ResourceAllocation is the CPU and memory allocation a resource pool or a
// vApp (a resource pool subtype) hands out to everything inside it. Its JSON
// fields are flattened into the owner's payload. A nil reservation or limit
// means vSphere did not expose one; a limit of -1 is unlimited.
type ResourceAllocation struct {
	CPUReservationMHz   *int64 `json:"cpu_reservation_mhz,omitempty"`
	CPULimitMHz         *int64 `json:"cpu_limit_mhz,omitempty"`
	CPUOverheadLimitMHz *int64 `json:"cpu_overhead_limit_mhz,omitempty"`
	CPUExpandable       bool   `json:"cpu_expandable"`
	CPUShares           int32  `json:"cpu_shares"`
	CPULevel            string `json:"cpu_level"`
	MemConfiguredMB     int64  `json:"mem_configured_mb"`
	MemReservationMB    *int64 `json:"mem_reservation_mb,omitempty"`
	MemLimitMB          *int64 `json:"mem_limit_mb,omitempty"`
	MemOverheadLimitMB  *int64 `json:"mem_overhead_limit_mb,omitempty"`
	MemExpandable       bool   `json:"mem_expandable"`
	MemShares           int32  `json:"mem_shares"`
	MemLevel            string `json:"mem_level"`
}

// VApp is a logical vSphere application container. Membership fields contain
// only direct children; nested vApps and resource pools are represented
// separately so a detail view never mistakes descendants for direct members.
//
// Status is the vApp's run state (started, stopped, ...); OverallStatus and
// ConfigStatus are the colours vSphere reports for it as a resource pool.
// Allocation and StartOrder are absent from captures before inventory
// schema 20, so a nil Allocation means "not recorded", never "no limits".
type VApp struct {
	Location
	Metadata               Metadata            `json:"metadata"`
	ID                     string              `json:"id"`
	Name                   string              `json:"name"`
	Status                 string              `json:"status"`
	OverallStatus          string              `json:"overall_status,omitempty"`
	ConfigStatus           string              `json:"config_status,omitempty"`
	ParentContainer        string              `json:"parent_container"`
	ParentVApp             string              `json:"parent_vapp,omitempty"`
	DirectVMCount          int                 `json:"direct_vm_count"`
	DirectVMs              []string            `json:"direct_vms"`
	DirectVMRefs           []string            `json:"direct_vm_refs,omitempty"`
	ChildVAppCount         int                 `json:"child_vapp_count"`
	ChildVApps             []string            `json:"child_vapps"`
	ChildVAppRefs          []string            `json:"child_vapp_refs,omitempty"`
	ChildResourcePoolCount int                 `json:"child_resource_pool_count"`
	ChildResourcePools     []string            `json:"child_resource_pools"`
	ChildResourcePoolRefs  []string            `json:"child_resource_pool_refs,omitempty"`
	Cluster                string              `json:"cluster"`
	ComputeResource        string              `json:"compute_resource"`
	Allocation             *ResourceAllocation `json:"allocation,omitempty"`
	StartOrder             []VAppStartEntry    `json:"start_order,omitempty"`
}

// VAppStartEntry is one member's place in a vApp's startup and shutdown
// sequence. Members with the same Order start together; a lower Order starts
// first, and DelaySeconds is the wait before the next group starts.
type VAppStartEntry struct {
	Ref              string `json:"ref"`
	Name             string `json:"name"`
	Order            int32  `json:"order"`
	DelaySeconds     int32  `json:"delay_seconds"`
	StartAction      string `json:"start_action,omitempty"`
	StopAction       string `json:"stop_action,omitempty"`
	StopDelaySeconds int32  `json:"stop_delay_seconds"`
	WaitForGuest     bool   `json:"wait_for_guest"`
}

// Datastore is a backing store for VM files.
type Datastore struct {
	Location
	Metadata      Metadata `json:"metadata"`
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Type          string   `json:"type"`
	Accessible    bool     `json:"accessible"`
	CapacityBytes int64    `json:"capacity_bytes"`
	FreeBytes     int64    `json:"free_bytes"`
	// UncommittedBytes is the space the datastore's thin disks may still
	// grow into, as vSphere's summary.uncommitted reports it. Nil means not
	// read: an older capture, or an inaccessible datastore, for which
	// vSphere does not report it.
	UncommittedBytes *int64           `json:"uncommitted_bytes,omitempty"`
	Maintenance      string           `json:"maintenance"`
	Files            []DatastoreFile  `json:"files,omitempty"`
	BrowseStatus     string           `json:"browse_status,omitempty"`
	BrowseError      string           `json:"browse_error,omitempty"`
	Backing          DatastoreBacking `json:"backing,omitempty"`
	BrowseTruncated  bool             `json:"browse_truncated,omitempty"`
	// FileInventory is the opt-in all-file inventory behind the vFileInfo
	// export. nil means the capture never requested it, which must never be
	// read as "no files". Orphan analysis does not consume it.
	FileInventory *DatastoreFileInventory `json:"file_inventory,omitempty"`
	// Details is the datastore's vDatastore configuration; see
	// DatastoreDetails.
	Details *DatastoreDetails `json:"details,omitempty"`
	// Alarms are the alarms triggered on the datastore, worst first, such as
	// vCenter's "Datastore usage on disk". AlarmsRead is false for a capture
	// predating inventory schema 37 and for an import, whose empty list is
	// then missing evidence, not "none".
	AlarmsRead bool    `json:"alarms_read,omitempty"`
	Alarms     []Alarm `json:"alarms,omitempty"`
	// VSANReserve is the capacity reserves of a vSAN datastore's cluster,
	// nil when not read: any other datastore type, a capture predating
	// inventory schema 39, or a vCenter whose vSAN service did not answer.
	VSANReserve *VSANCapacityReserve `json:"vsan_reserve,omitempty"`
}

// DatastoreBacking identifies the storage a datastore is presented from, so
// the same LUN or NFS export reached through two vCenters under two display
// names can be recognized as one thing. Every field is optional: a vCenter
// that will not answer leaves it empty, which is evidence of blindness, not
// of difference. Local is deliberate — a local datastore is never shared, so
// it must never join two contexts together.
type DatastoreBacking struct {
	URL       string   `json:"url,omitempty"`
	VMFSUUID  string   `json:"vmfs_uuid,omitempty"`
	Extents   []string `json:"extents,omitempty"`
	NASRemote string   `json:"nas_remote,omitempty"`
	VVolID    string   `json:"vvol_id,omitempty"`
	Local     bool     `json:"local,omitempty"`
}

// DatastoreFile is read-only metadata returned by an opt-in datastore browser
// query. Path is the canonical [datastore] relative path used to join files to
// VM disk backing paths; content is never downloaded.
type DatastoreFile struct {
	Path      string    `json:"path"`
	SizeBytes int64     `json:"size_bytes"`
	Modified  time.Time `json:"modified,omitempty"`
}

// DatastoreEntryType distinguishes the two things a directory listing can
// contain. It is a string rather than a bool so a listing renders the same way
// it reads — "folder" and "file", never "isDir: true".
type DatastoreEntryType string

const (
	DatastoreEntryFile   DatastoreEntryType = "file"
	DatastoreEntryFolder DatastoreEntryType = "folder"
)

// DatastoreEntry is one row of an interactive directory listing.
//
// It is deliberately not DatastoreFile. That type is assessment evidence: it
// exists to be persisted and joined to VM disk backing paths, so it carries
// only what an orphan analysis needs and only ever describes a VMDK. This one
// is a transient view of one directory as an operator is looking at it, so it
// carries the leaf name and the file/folder distinction that a browser has to
// render, and is never written to a capture.
type DatastoreEntry struct {
	Name      string
	Path      string
	Type      DatastoreEntryType
	SizeBytes int64
	Modified  time.Time
}

// DatastoreVMReference identifies a VM or template disk attached to a
// datastore. It is returned by an operator-triggered relationship lookup and
// is never persisted as part of the normal datastore inventory.
type DatastoreVMReference struct {
	Context     string
	VMID        string
	VMName      string
	Template    bool
	DiskLabel   string
	BackingPath string
}

// DatastoreReferenceListing reports the relationship lookup together with
// coverage. An empty References slice is authoritative only when CheckedVMs
// equals TotalVMs and Problems is empty.
type DatastoreReferenceListing struct {
	References []DatastoreVMReference
	TotalVMs   int
	CheckedVMs int
	Problems   []string
}

func (r DatastoreReferenceListing) Complete() bool {
	return r.TotalVMs == r.CheckedVMs && len(r.Problems) == 0
}

// DatastoreListing is one answered browser query together with its own
// provenance. Truncated is a field rather than something folded into the
// entries because a partial result that reads as a complete one is precisely
// the failure this browser exists to avoid: "the file is not on this
// datastore" and "the file is not in the first thousand results" are different
// answers.
type DatastoreListing struct {
	Entries   []DatastoreEntry
	Truncated bool
}

// UsedBytes is capacity minus free space.
func (d Datastore) UsedBytes() int64 {
	if d.CapacityBytes <= 0 {
		return 0
	}
	return d.CapacityBytes - d.FreeBytes
}

// UsedPercent is the fraction of the datastore in use, 0 when unknown.
func (d Datastore) UsedPercent() float64 {
	if d.CapacityBytes <= 0 {
		return 0
	}
	return float64(d.UsedBytes()) / float64(d.CapacityBytes) * 100
}

// Network is a port group or network the VMs attach to.
type Network struct {
	Location
	Metadata   Metadata `json:"metadata"`
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Type       string   `json:"type"`
	Switch     string   `json:"switch,omitempty"`
	VLAN       string   `json:"vlan,omitempty"`
	Accessible bool     `json:"accessible"`
}

// Inventory is everything enumerated from one vCenter at one moment.
//
// A partial result is a valid result: ListInventory keeps going after one
// kind fails to list — a limited-permission account that can see VMs but not
// Datastores is a normal shape, not a reason to discard everything it could
// read. Errors records what did not come back; every kind missing from it
// enumerated cleanly, even if empty.
type Inventory struct {
	Context       string           `json:"context"`
	VMs           []VM             `json:"vms"`
	Templates     []VM             `json:"templates"`
	Hosts         []Host           `json:"hosts"`
	Clusters      []Cluster        `json:"clusters"`
	ResourcePools []ResourcePool   `json:"resource_pools"`
	DVSwitches    []DVSwitch       `json:"dv_switches"`
	VApps         []VApp           `json:"vapps"`
	Datastores    []Datastore      `json:"datastores"`
	Networks      []Network        `json:"networks"`
	Errors        []InventoryError `json:"errors,omitempty"`
}

// InventoryError is one resource kind ListInventory could not enumerate.
type InventoryError struct {
	Kind    Kind   `json:"kind"`
	Message string `json:"message"`
}

// ErrorFor returns the reason kind failed to list, or false if it enumerated
// cleanly (which includes kinds this Inventory never attempted).
func (i *Inventory) ErrorFor(kind Kind) (string, bool) {
	for _, e := range i.Errors {
		if e.Kind == kind {
			return e.Message, true
		}
	}
	return "", false
}

// Slice extracts one fetch group's share of i as its own Inventory — the
// inverse of ApplyGroup, and the counterpart a Backend whose data is already
// fully assembled (a fixed test fixture, a demo estate) uses to answer
// InventoryHandle.FetchGroup without a real per-group retrieval behind it.
func (i *Inventory) Slice(group FetchGroup) *Inventory {
	part := &Inventory{Context: i.Context}
	switch group {
	case GroupVMs:
		part.VMs, part.Templates = i.VMs, i.Templates
	case GroupHosts:
		part.Hosts = i.Hosts
	case GroupClusters:
		part.Clusters = i.Clusters
	case GroupResourcePools:
		part.ResourcePools = i.ResourcePools
	case GroupDVSwitches:
		part.DVSwitches = i.DVSwitches
	case GroupVApps:
		part.VApps = i.VApps
	case GroupDatastores:
		part.Datastores = i.Datastores
	case GroupNetworks:
		part.Networks = i.Networks
	}
	for _, e := range i.Errors {
		if GroupFor(e.Kind) == group {
			part.Errors = append(part.Errors, e)
		}
	}
	return part
}

// ApplyGroup folds one FetchGroup's result into i: on success it replaces
// i's fields for that group's kinds with part's; on failure it leaves them
// exactly as they were. i.Errors is updated for the group's kinds either
// way, replacing whatever i previously recorded for them.
//
// This is what lets a refresh that fails for one kind keep showing the last
// data that kind did have while every other kind still updates normally —
// stale-while-revalidate applied per kind, the same promise ListInventory
// already made per context. It is also what a first-ever load uses to
// assemble the whole Inventory: called once per group against a blank
// Inventory, "leave it as it was" and "replace it" agree, since a blank
// field either way is blank.
func (i *Inventory) ApplyGroup(group FetchGroup, part *Inventory) {
	failed := len(part.Errors) > 0
	kept := i.Errors[:0]
	for _, e := range i.Errors {
		if GroupFor(e.Kind) != group {
			kept = append(kept, e)
		}
	}
	i.Errors = append(kept, part.Errors...)
	if failed {
		return
	}
	switch group {
	case GroupVMs:
		i.VMs = part.VMs
		i.Templates = part.Templates
	case GroupHosts:
		i.Hosts = part.Hosts
	case GroupClusters:
		i.Clusters = part.Clusters
	case GroupResourcePools:
		i.ResourcePools = part.ResourcePools
	case GroupDVSwitches:
		i.DVSwitches = part.DVSwitches
	case GroupVApps:
		i.VApps = part.VApps
	case GroupDatastores:
		i.Datastores = part.Datastores
	case GroupNetworks:
		i.Networks = part.Networks
	}
}

// MergeGroup folds one page of a fetch group into i, appending to what that
// group already holds rather than replacing it — which is what ApplyGroup
// does, and what a group's completed result should still do.
//
// Pages arrive in the server's traversal order, so each merge re-sorts the
// slices it touched. A list that grows while somebody is reading it has to
// stay in order, or the row under the cursor moves for no reason visible on
// screen.
func (i *Inventory) MergeGroup(group FetchGroup, part *Inventory) {
	if part == nil {
		return
	}
	switch group {
	case GroupVMs:
		i.VMs = sortByName(append(i.VMs, part.VMs...), func(v VM) string { return v.Name })
		i.Templates = sortByName(append(i.Templates, part.Templates...), func(v VM) string { return v.Name })
	case GroupHosts:
		i.Hosts = sortByName(append(i.Hosts, part.Hosts...), func(h Host) string { return h.Name })
	case GroupClusters:
		i.Clusters = sortByName(append(i.Clusters, part.Clusters...), func(c Cluster) string { return c.Name })
	case GroupResourcePools:
		i.ResourcePools = sortByName(append(i.ResourcePools, part.ResourcePools...), func(r ResourcePool) string { return r.Name })
	case GroupDVSwitches:
		i.DVSwitches = sortByName(append(i.DVSwitches, part.DVSwitches...), func(d DVSwitch) string { return d.Name })
	case GroupVApps:
		i.VApps = sortByName(append(i.VApps, part.VApps...), func(v VApp) string { return v.Name })
	case GroupDatastores:
		i.Datastores = sortByName(append(i.Datastores, part.Datastores...), func(d Datastore) string { return d.Name })
	case GroupNetworks:
		i.Networks = sortByName(append(i.Networks, part.Networks...), func(n Network) string { return n.Name })
	}
}

func sortByName[T any](items []T, name func(T) string) []T {
	sort.SliceStable(items, func(a, b int) bool { return name(items[a]) < name(items[b]) })
	return items
}

// Counts renders a one-line summary, used by status output and by the
// interface's message line.
func (i *Inventory) Counts() string {
	return strings.Join([]string{
		plural(len(i.VMs), "VM"),
		plural(len(i.Templates), "template"),
		plural(len(i.Hosts), "host"),
		plural(len(i.Clusters), "cluster"),
		plural(len(i.VApps), "vApp"),
		plural(len(i.Datastores), "datastore"),
		plural(len(i.Networks), "network"),
	}, ", ")
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}

// MetadataTally accumulates one metadata source's per-object states into a
// collection-level status: available only when every object is, partial when
// some are, and otherwise the most actionable failure -- a privilege grant,
// then a missing service, then a retry.
type MetadataTally struct {
	Total, Available int
	counts           map[string]int
	firstError       string
}

var metadataFailurePriority = []string{MetadataDenied, MetadataUnsupported, MetadataUnavailable, MetadataNotRecorded}

// Add records one object's status for the source.
func (t *MetadataTally) Add(status, message string) {
	status = MetadataStatus(status)
	t.Total++
	if status == MetadataAvailable {
		t.Available++
		return
	}
	if t.counts == nil {
		t.counts = map[string]int{}
	}
	t.counts[status]++
	if t.firstError == "" {
		t.firstError = message
	}
}

// FirstError is the first failure message recorded.
func (t MetadataTally) FirstError() string { return t.firstError }

// Breakdown lists the failure states with their object counts, most
// actionable first, e.g. "1 denied, 2 unavailable".
func (t MetadataTally) Breakdown() string {
	var parts []string
	seen := map[string]bool{}
	for _, status := range metadataFailurePriority {
		if n := t.counts[status]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, strings.ReplaceAll(status, "_", " ")))
			seen[status] = true
		}
	}
	var other []string
	for status := range t.counts {
		if !seen[status] {
			other = append(other, status)
		}
	}
	sort.Strings(other)
	for _, status := range other {
		parts = append(parts, fmt.Sprintf("%d %s", t.counts[status], strings.ReplaceAll(status, "_", " ")))
	}
	return strings.Join(parts, ", ")
}

// Result returns the collection-level status and a description of the gap.
func (t MetadataTally) Result() (string, string) {
	if t.Total == 0 {
		return MetadataNotApplicable, ""
	}
	if t.Available == t.Total {
		return MetadataAvailable, ""
	}
	message := t.firstError
	if message == "" {
		message = "source not readable"
	}
	if t.Available > 0 {
		return MetadataPartial, fmt.Sprintf("%d of %d objects: %s", t.Total-t.Available, t.Total, message)
	}
	for _, status := range metadataFailurePriority {
		if t.counts[status] > 0 {
			return status, message
		}
	}
	return MetadataUnavailable, message
}
