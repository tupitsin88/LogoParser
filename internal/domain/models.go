package domain

import "time"

type LogStatus string

const (
	LogStatusPending LogStatus = "pending"
	LogStatusParsed  LogStatus = "parsed"
	LogStatusFailed  LogStatus = "failed"
)

type NodeType int

const (
	NodeTypeUnknown NodeType = 0
	NodeTypeHost    NodeType = 1
	NodeTypeSwitch  NodeType = 2
)

type Log struct {
	ID           int64
	SourcePath   string
	Status       LogStatus
	ErrorMessage string
	NodesCount   int
	PortsCount   int
	UploadedAt   time.Time
	ParsedAt     *time.Time
}

type Node struct {
	ID              int64
	LogID           int64
	GUID            string
	Description     string
	Type            NodeType
	NumPorts        int
	SystemImageGUID string
	PortGUID        string
}

type Port struct {
	ID              int64
	LogID           int64
	NodeGUID        string
	GUID            string
	Number          int
	State           string
	PhysicalState   string
	LinkSpeedActive string
	LinkWidthActive string
	RawFields       map[string]string
}

type NodeInfo struct {
	ID                     int64
	LogID                  int64
	NodeGUID               string
	SerialNumber           string
	PartNumber             string
	Revision               string
	ProductName            string
	Endianness             *int
	EnableEndiannessPerJob *int
	ReproducibilityDisable *int
	RawFields              map[string]string
}

type Topology struct {
	LogID int64
	Nodes []TopologyNode
}

type TopologyNode struct {
	Node  Node
	Ports []Port
	Info  *NodeInfo
}
