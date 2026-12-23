package http

// Các struct trong file này là HỢP ĐỒNG DÂY DẪN với client.
//
// Tên trường JSON khớp api/components/schemas.yaml#/ProductDetail.
//
// GHI CHÚ QUAN TRỌNG — những trường CHƯA có:
//
//	price_from, compare_at_price  → tra qua listBuyBoxPrices
//	available, buy_box_offer      → tra qua /products/{id}/offers
//	rating                        → module review (Phase 2)
//	(size_recommendation ĐÃ có từ 16/09 — xem ADR-0019)
//
// Hai dòng đầu KHÔNG phải "chưa làm" — chúng sẽ không bao giờ nằm ở đây.
// Giá và buy box thuộc về OFFER, và `product` cùng tầng với `marketplace`
// nên không gọi được. Buy box còn quyết theo SKU nữa: một chiếc áo có size
// S, M, L thì mỗi size là một cuộc cạnh tranh riêng, người thắng có thể
// khác nhau — nên "buy box của sản phẩm" không có nghĩa. Đặc tả đã bỏ hai
// trường đó (P3-20).
//
// Chúng được BỎ QUA thay vì trả giá trị bịa (0 đồng, available: true).
// Giá bịa hiển thị lên trang là sai lệch cho khách; `available: true` khi
// chưa có tồn kho sẽ khiến khách đặt hàng không có thật.
//
// Nhờ `omitempty`, client viết theo đặc tả vẫn hoạt động — trường thiếu
// khác với trường sai.

// productDetail khớp schemas.yaml#/ProductDetail.
type productDetail struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Slug        string `json:"slug,omitempty"`
	Description string `json:"description,omitempty"`

	Brand      *brandRef      `json:"brand,omitempty"`
	Collection *collectionRef `json:"collection,omitempty"`
	CategoryID string         `json:"category_id,omitempty"`

	ProductType  string `json:"product_type,omitempty"`
	GenderTarget string `json:"gender_target,omitempty"`

	// Ba trường đặc thù thời trang — tác động TRỰC TIẾP tới tỷ lệ hoàn hàng.
	MaterialComposition string `json:"material_composition,omitempty"`
	CareInstructions    string `json:"care_instructions,omitempty"`
	OriginCountry       string `json:"origin_country,omitempty"`

	Images []image `json:"images,omitempty"`

	// Variants không dùng omitempty: đặc tả khai báo bắt buộc, và mảng rỗng
	// khác với thiếu trường.
	Variants []variant `json:"variants"`

	SizeChart *sizeChart `json:"size_chart,omitempty"`

	// SizeRecommendation là nil với khách chưa đăng nhập hoặc chưa có lịch
	// sử — đặc tả khai kiểu nullable đúng vì thế.
	//
	// Nó KHÔNG được đoán: một gợi ý sai làm khách chọn nhầm rồi đổ lỗi cho
	// nền tảng, tức là làm TĂNG đúng tỷ lệ hoàn hàng mà nó sinh ra để giảm.
	SizeRecommendation *sizeRecommendation `json:"size_recommendation,omitempty"`
}

// sizeRecommendation khớp schemas.yaml#/ProductDetail/size_recommendation.
type sizeRecommendation struct {
	SuggestedSize string `json:"suggested_size"`

	// Reason: PREVIOUS_PURCHASE hoặc RETURN_HISTORY.
	//
	// BODY_MEASUREMENTS có trong đặc tả nhưng chưa dùng được — khách chưa
	// lưu số đo ở đâu cả.
	Reason string `json:"reason"`
}

// brandRef khớp schemas.yaml#/BrandRef.
//
// Name dùng omitempty dù đặc tả khai báo BẮT BUỘC. Lý do: tên thương hiệu
// thuộc module catalog, và module product KHÔNG gọi catalog ở tầng trình
// bày (mỗi request sản phẩm sẽ kéo theo một request catalog).
//
// Trả `"name": ""` tệ hơn là bỏ trường: chuỗi rỗng trông như dữ liệu hợp lệ
// và sẽ hiển thị thành khoảng trắng trên trang, còn trường thiếu thì client
// biết là chưa có và đi lấy từ nguồn khác.
type brandRef struct {
	ID      string `json:"id"`
	Name    string `json:"name,omitempty"`
	Slug    string `json:"slug,omitempty"`
	LogoURL string `json:"logo_url,omitempty"`
}

// collectionRef khớp schemas.yaml#/CollectionRef. Xem ghi chú ở brandRef
// về việc Name dùng omitempty.
type collectionRef struct {
	ID     string `json:"id"`
	Name   string `json:"name,omitempty"`
	Season string `json:"season,omitempty"`
}

// image khớp schemas.yaml#/Image.
type image struct {
	URL string `json:"url"`
	// Alt bắt buộc cho khả năng tiếp cận và SEO.
	Alt   string `json:"alt,omitempty"`
	Order int    `json:"order"`
}

// variant khớp schemas.yaml#/Variant.
type variant struct {
	ID    string `json:"id"`
	Color string `json:"color,omitempty"`

	// ColorHex là Ô MÀU THẬT, dạng "#RRGGBB".
	//
	// omitempty vì nó TÙY CHỌN: nhà bán chưa khai thì giao diện hiện ô
	// chữ như cũ. Trả chuỗi rỗng tệ hơn là bỏ trường — "#" rỗng hiện ra
	// thành ô đen hoặc trong suốt, và khách chọn theo thứ nhìn thấy.
	ColorHex string `json:"color_hex,omitempty"`

	Images []image      `json:"images,omitempty"`
	SKUs   []skuSummary `json:"skus"`
}

// skuSummary khớp schemas.yaml#/SKUSummary.
//
// KHÔNG có trường `available`: tồn kho thuộc module inventory (giai đoạn 3).
// Trả `available: true` khi chưa biết sẽ khiến khách đặt hàng không có thật.
type skuSummary struct {
	ID      string `json:"id"`
	SKUCode string `json:"sku_code,omitempty"`
	Size    string `json:"size,omitempty"`
}

// sizeChart khớp common.yaml#/schemas/SizeChart.
//
// KHÔNG có `product_type`: đặc tả không khai, và chi tiết sản phẩm đã trả
// `product_type` của chính nó ở cấp trên — bảng size luôn tra theo đúng
// loại đó nên bản sao thứ hai chỉ tạo chỗ cho hai giá trị lệch nhau.
type sizeChart struct {
	ID      string           `json:"id,omitempty"`
	System  string           `json:"system,omitempty"`
	Note    string           `json:"note,omitempty"`
	Entries []sizeChartEntry `json:"entries"`
}

type sizeChartEntry struct {
	Size         string            `json:"size"`
	Measurements map[string]string `json:"measurements,omitempty"`
}

// productSummary khớp schemas.yaml#/ProductSummary — dùng cho danh sách.
type productSummary struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Slug            string    `json:"slug,omitempty"`
	Brand           *brandRef `json:"brand,omitempty"`
	PrimaryImageURL string    `json:"primary_image_url,omitempty"`

	// AvailableColors liệt kê màu có trong danh mục.
	//
	// LƯU Ý: đặc tả nói available_sizes chỉ liệt kê size CÒN HÀNG. Chưa có
	// module inventory nên KHÔNG trả trường đó — liệt kê size đã hết là
	// đúng cái trải nghiệm tệ mà đặc tả muốn tránh.
	AvailableColors []string `json:"available_colors,omitempty"`
}

// productListResponse là danh sách sản phẩm.
type productListResponse struct {
	Data       []productSummary `json:"data"`
	Pagination paginationJSON   `json:"pagination"`
}

type paginationJSON struct {
	NextCursor *string `json:"next_cursor"`
	HasMore    bool    `json:"has_more"`
}

type sizeListResponse struct {
	Data []string `json:"data"`
}
