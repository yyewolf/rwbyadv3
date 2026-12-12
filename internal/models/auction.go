package models

func (a *Auction) GetLatestBid() (*AuctionBid, bool) {
	if len(a.Bids) == 0 {
		return nil, false
	}

	return &a.Bids[0], true
}

func (a *Auction) GetPrice() int64 {
	bid, ok := a.GetLatestBid()
	if !ok {
		return 0
	}

	return bid.Price
}
