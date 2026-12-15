package upload

import (
	"github.com/google/uuid"
	eh "github.com/looplab/eventhorizon"
)

const AgentAggregateType = eh.AggregateType("AggregateType_Upload")
const FileRootPath = "/var/data/kendoDDD/"

// 单例聚合根的特殊实例，ID为NIL
var aggregateRootID, _ = uuid.Parse("aa13fb67-bb91-481b-81a0-cc4b20d00511")
var SingleUploadAgg *uploadAggregate
