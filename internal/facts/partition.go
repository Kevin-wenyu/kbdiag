package facts

const (
	PartitionSummaryID = "obj.partition.summary"
	PartitionNodesID   = "obj.partition.nodes"
	PartitionSchemasID = "obj.partition.schemas"
	PartitionBoundsID  = "obj.partition.bounds"
)

type PartitionOptions struct {
	Target, By, GroupBy      string
	Schemas                  []string
	Tree, Bounds, AllSchemas bool
	Limit                    int
}
type Partition struct {
	OID, Parent, DefaultOID      uint32
	Schema, Name, Kind, Strategy string
	Keys                         []string
	Bytes                        int64 // -1 when unknown
	Hidden                       bool
}
type Partitions struct {
	Status Status
	Reason string
	Rows   []Partition
}
type PartitionBounds struct {
	Status Status
	Reason string
	Values map[uint32]string
}
