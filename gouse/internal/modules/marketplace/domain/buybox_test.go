package domain_test

import (
	"testing"
	"time"

	"github.com/fashion-commerce/platform/internal/kernel/ids"
	"github.com/fashion-commerce/platform/internal/kernel/money"
	"github.com/fashion-commerce/platform/internal/modules/marketplace/domain"
)

var testNow = time.Date(2026, 8, 13, 10, 0, 0, 0, time.UTC)

func vnd(n int64) money.Money { return money.MustNew(n, money.VND) }

func newOffer(t *testing.T, price int64, handling int) *domain.Offer {
	t.Helper()
	o, err := domain.NewOffer(domain.NewOfferParams{
		SKUID:             ids.MustNew(ids.PrefixSKU),
		SellerID:          ids.MustNew(ids.PrefixSeller),
		Price:             vnd(price),
		HandlingTimeHours: handling,
		Now:               testNow,
	})
	if err != nil {
		t.Fatalf("NewOffer: %v", err)
	}
	if err := o.Activate(testNow); err != nil {
		t.Fatalf("Activate: %v", err)
	}
	return o
}

// candidate dựng ứng viên CÒN HÀNG — mặc định của phần lớn bài test, vốn
// đang thử các quy tắc khác (giá, thời gian xử lý, trạng thái nhà bán).
// Bài thử riêng điều kiện tồn kho tự dựng lấy.
func candidate(o *domain.Offer, active bool, perf int) domain.BuyBoxCandidate {
	return domain.BuyBoxCandidate{
		Offer: o, SellerActive: active, InStock: true, ProductSellable: true,
		PerformanceScore: perf,
	}
}

// RÀNG BUỘC BẮT BUỘC (mục 4): seller không hoạt động thì offer KHÔNG được
// thắng buy box, kể cả khi giá tốt nhất.
func TestInactiveSellerCannotWinBuyBox(t *testing.T) {
	cheapest := newOffer(t, 100000, 24) // giá tốt nhất
	pricier := newOffer(t, 200000, 24)

	got := domain.SelectBuyBox([]domain.BuyBoxCandidate{
		candidate(cheapest, false, 100), // seller bị đình chỉ
		candidate(pricier, true, 50),
	}, domain.DefaultWeights)

	if got.Winner == nil {
		t.Fatal("phải có offer thắng")
	}
	if got.Winner.ID() != pricier.ID() {
		t.Error("offer của seller bị đình chỉ đã thắng buy box dù giá tốt hơn")
	}
}

// Sản phẩm bị gỡ thì offer của nó không thắng, dù chính offer vẫn ACTIVE.
func TestOfferOfAnUnsellableProductCannotWinBuyBox(t *testing.T) {
	removed := candidate(newOffer(t, 100000, 24), true, 100)
	removed.ProductSellable = false
	available := candidate(newOffer(t, 300000, 24), true, 50)

	got := domain.SelectBuyBox([]domain.BuyBoxCandidate{removed, available}, domain.DefaultWeights)
	if got.Winner == nil || got.Winner.ID() != available.Offer.ID() {
		t.Error("offer của sản phẩm bị gỡ đã thắng buy box")
	}
}

// Offer có TRẠNG THÁI không bán được thì không thắng, dù giá và hiệu suất
// đều tốt hơn.
//
// Ba trạng thái dưới đây là TẤT CẢ các trạng thái không bán được còn lại
// sau khi bỏ OUT_OF_STOCK khỏi enum (P3-23). Hết hàng nay không phải một
// trạng thái của offer nữa: nó bị loại ở tầng ứng dụng, nơi biết tồn kho —
// xem TestOutOfStockOfferIsNoLongerSellable trong module_test.go.
func TestOnlySellableOffersCanWinBuyBox(t *testing.T) {
	cases := map[string]func(*domain.Offer) error{
		"nháp":     func(o *domain.Offer) error { return nil },
		"đình chỉ": func(o *domain.Offer) error { return o.Suspend(testNow) },
		"lưu trữ":  func(o *domain.Offer) error { return o.Archive(testNow) },
	}

	for name, apply := range cases {
		t.Run(name, func(t *testing.T) {
			var notSellable *domain.Offer
			if name == "nháp" {
				// DRAFT: dựng thẳng, KHÔNG Activate.
				o, err := domain.NewOffer(domain.NewOfferParams{
					SKUID:             ids.MustNew(ids.PrefixSKU),
					SellerID:          ids.MustNew(ids.PrefixSeller),
					Price:             vnd(100000),
					HandlingTimeHours: 24,
					Now:               testNow,
				})
				if err != nil {
					t.Fatalf("NewOffer: %v", err)
				}
				notSellable = o
			} else {
				notSellable = newOffer(t, 100000, 24)
				if err := apply(notSellable); err != nil {
					t.Fatalf("đặt trạng thái %s: %v", name, err)
				}
			}
			if notSellable.IsSellable() {
				t.Fatalf("%s vẫn IsSellable — bài test không kiểm được gì", name)
			}

			sellableOffer := newOffer(t, 300000, 24)
			got := domain.SelectBuyBox([]domain.BuyBoxCandidate{
				candidate(notSellable, true, 100),
				candidate(sellableOffer, true, 50),
			}, domain.DefaultWeights)

			if got.Winner == nil || got.Winner.ID() != sellableOffer.ID() {
				t.Errorf("offer %s đã thắng buy box dù giá rẻ hơn", name)
			}
		})
	}
}

// Không ứng viên nào hợp lệ thì trả nil, KHÔNG panic.
func TestNoEligibleCandidateReturnsNil(t *testing.T) {
	suspendedOffer := newOffer(t, 100000, 24)

	for _, name := range []string{"danh sách rỗng", "toàn seller đình chỉ", "toàn nil"} {
		var list []domain.BuyBoxCandidate
		switch name {
		case "toàn seller đình chỉ":
			list = []domain.BuyBoxCandidate{candidate(suspendedOffer, false, 50)}
		case "toàn nil":
			list = []domain.BuyBoxCandidate{{Offer: nil, SellerActive: true, InStock: true, ProductSellable: true}}
		}
		if got := domain.SelectBuyBox(list, domain.DefaultWeights); got.Winner != nil {
			t.Errorf("%s: mong nil, nhận %v", name, got.Winner.ID())
		}
	}
}

// CẢNH BÁO VỀ CẠNH TRANH GIÁ (mục 4): nếu buy box CHỈ dựa vào giá thấp
// nhất, seller đua giảm giá tới mức không bền vững và cắt giảm chất lượng
// dịch vụ.
//
// Test này bảo vệ nguyên tắc đó: một offer đắt hơn nhưng giao nhanh hơn và
// hiệu suất tốt hơn PHẢI thắng được offer giá rẻ nhất.
func TestCheapAloneIsNotEnoughToWinBuyBox(t *testing.T) {
	// Rẻ hơn 10% nhưng giao chậm gấp 5 lần và hiệu suất kém.
	cheapButBad := newOffer(t, 90000, 120)
	pricierButBetter := newOffer(t, 100000, 24)

	got := domain.SelectBuyBox([]domain.BuyBoxCandidate{
		candidate(cheapButBad, true, 10),
		candidate(pricierButBetter, true, 100),
	}, domain.DefaultWeights)

	if got.Winner == nil {
		t.Fatal("phải có offer thắng")
	}
	if got.Winner.ID() != pricierButBetter.ID() {
		t.Error("buy box chỉ nhìn giá — seller sẽ đua giảm giá và cắt chất lượng dịch vụ")
	}
}

// Cùng chất lượng thì giá THẤP hơn thắng — khách được lợi.
func TestSameQualityLowerPriceWins(t *testing.T) {
	cheap := newOffer(t, 100000, 24)
	expensive := newOffer(t, 200000, 24)

	got := domain.SelectBuyBox([]domain.BuyBoxCandidate{
		candidate(expensive, true, 50),
		candidate(cheap, true, 50),
	}, domain.DefaultWeights)

	if got.Winner == nil || got.Winner.ID() != cheap.ID() {
		t.Error("cùng chất lượng nhưng giá cao hơn lại thắng")
	}
}

// Kết quả phải ỔN ĐỊNH: buy box nhảy qua lại giữa hai offer ngang điểm sẽ
// làm khách thấy giá đổi liên tục khi tải lại trang.
func TestBuyBoxResultIsStable(t *testing.T) {
	a := newOffer(t, 100000, 24)
	b := newOffer(t, 100000, 24)
	c := newOffer(t, 100000, 24)

	list := []domain.BuyBoxCandidate{
		candidate(a, true, 50), candidate(b, true, 50), candidate(c, true, 50),
	}

	first := domain.SelectBuyBox(list, domain.DefaultWeights)
	for i := 0; i < 50; i++ {
		got := domain.SelectBuyBox(list, domain.DefaultWeights)
		if got.Winner.ID() != first.Winner.ID() {
			t.Fatalf("kết quả đổi giữa các lần gọi: %s rồi %s",
				first.Winner.ID(), got.Winner.ID())
		}
	}
}

// Điểm được trả ra để seller hiểu vì sao mình không thắng.
//
// Mô hình hộp đen tạo tranh chấp không giải quyết được và cảm giác bất
// công — dẫn tới seller rời nền tảng.
func TestReturnsScoreAndCompetingOfferCount(t *testing.T) {
	a := newOffer(t, 100000, 24)
	b := newOffer(t, 150000, 48)
	c := newOffer(t, 200000, 72)

	got := domain.SelectBuyBox([]domain.BuyBoxCandidate{
		candidate(a, true, 80), candidate(b, true, 60), candidate(c, true, 40),
	}, domain.DefaultWeights)

	if got.Winner == nil {
		t.Fatal("phải có offer thắng")
	}
	if got.Score <= 0 || got.Score > 100 {
		t.Errorf("điểm = %d, mong trong khoảng (0, 100]", got.Score)
	}
	if got.OtherCount != 2 {
		t.Errorf("số offer cạnh tranh = %d, mong 2", got.OtherCount)
	}
}

// Chỉ có MỘT offer thì nó thắng với điểm tối đa — không bị phạt vì thiếu
// đối thủ để so sánh.
func TestASingleOfferWinsWithTheMaxScore(t *testing.T) {
	only := newOffer(t, 500000, 72)

	got := domain.SelectBuyBox([]domain.BuyBoxCandidate{
		candidate(only, true, 100),
	}, domain.DefaultWeights)

	if got.Winner == nil || got.Winner.ID() != only.ID() {
		t.Fatal("offer duy nhất phải thắng")
	}
	if got.Score != 100 {
		t.Errorf("điểm = %d, mong 100 — không có đối thủ thì không bị phạt", got.Score)
	}
	if got.OtherCount != 0 {
		t.Errorf("số offer cạnh tranh = %d, mong 0", got.OtherCount)
	}
}

// RÀNG BUỘC BẮT BUỘC (mục 4): SKU hết hàng thì KHÔNG offer nào thắng buy
// box, kể cả offer ACTIVE của nhà bán đang hoạt động với giá tốt nhất.
//
// Điều kiện này TỪNG nằm ở tầng application — nó lọc hẳn SKU hết hàng
// trước khi dựng ứng viên, nên domain không biết gì về tồn kho và
// `SelectBuyBox` phải chép lại một phần quy tắc "khách mua được không".
// Đưa vào đây để cả ba nơi dùng chung `CanCustomerBuy`.
func TestNobodyWinsBuyBoxWhenOutOfStock(t *testing.T) {
	cheapestOffer := newOffer(t, 100000, 24)
	pricier := newOffer(t, 200000, 24)

	depletedList := []domain.BuyBoxCandidate{
		{Offer: cheapestOffer, SellerActive: true, InStock: false, ProductSellable: true, PerformanceScore: 100},
		{Offer: pricier, SellerActive: true, InStock: false, ProductSellable: true, PerformanceScore: 100},
	}
	if got := domain.SelectBuyBox(depletedList, domain.DefaultWeights); got.Winner != nil {
		t.Errorf("hết hàng mà vẫn có người thắng: %v", got.Winner.ID())
	}

	// Còn hàng thì vẫn chọn được — nếu không, bài trên xanh vì lý do khác.
	inStockList := []domain.BuyBoxCandidate{
		candidate(cheapestOffer, true, 100),
		candidate(pricier, true, 100),
	}
	got := domain.SelectBuyBox(inStockList, domain.DefaultWeights)
	if got.Winner == nil {
		t.Fatal("còn hàng mà không ai thắng — bài test không kiểm được gì")
	}
	if got.Winner.ID() != cheapestOffer.ID() {
		t.Errorf("người thắng = %v, mong offer rẻ nhất", got.Winner.ID())
	}
}
