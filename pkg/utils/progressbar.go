package utils

type ProgressBar struct {
	Total       int64
	Current     int64
	Description string
}

func NewProgressBar(total int64, description string) *ProgressBar {
	return &ProgressBar{
		Total:       total,
		Current:     0,
		Description: description,
	}
}

// func (pb *ProgressBar) Update(current int64) {
// 	pb.Current = current
// 	percentage := float64(pb.Current) / float64(pb.Total) * 100
// 	fmt.Printf("\r%s: %.2f%% (%d/%d)", pb.Description, percentage, pb.Current, pb.Total)
// }
// func (pb *ProgressBar) Finish() {

// 	pb.Current = pb.Total
// 	fmt.Printf("\r%s: 100.00%% (%d/%d)\n", pb.Description, pb.Current, pb.Total)
// }
