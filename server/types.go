package server

type ModelsResponse struct {
	Object string                 `json:"object"`
	Data   []ModelsResponse_Model `json:"data"`
}

type ModelsResponse_Model struct {
	ID     string `json:"id"`
	Object string `json:"object"`
}
