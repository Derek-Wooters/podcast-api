package importer

import "strings"

// httpsHosts are listed in the dump with http:// addresses but also serve their feeds over https,
// so their shows are kept with the address changed. Several feeds from each were checked on
// 2027-01-01. Other http:// shows are left out, because an app may not be able to load them.
// After changing this list, raise format.Version.
var httpsHosts = []string{
	"api.rtve.es",
	"api.stvr.sk",
	"balado.ckrl.qc.ca",
	"cast.rocks",
	"fapi-top.prisasd.com",
	"feed.informer.com",
	"feeds.accessmedia.nz",
	"feeds.ancientfaith.com",
	"feeds.djpod.com",
	"feeds.feedburner.com",
	"feeds.podtrac.com",
	"feeds2.feedburner.com",
	"minicast.imbc.com",
	"podcast.cism893.ca",
	"podcast.rtvslo.si",
	"promodj.com",
	"rss.castbox.fm",
	"rss.lizhi.fm",
	"sanfrancisco.granicus.com",
	"wizard2.sbs.co.kr",
	"www.loyalbooks.com",
	"www.radioomega.fr",
	"www.rtve.es",
	"www.srf.ch",
	"www.ximalaya.com",
	"www3.nhk.or.jp",
}

// quotedHosts is httpsHosts as a list for SQL.
func quotedHosts() string { return "'" + strings.Join(httpsHosts, "', '") + "'" }
