// Package data is a piece of data at an address, and its copy here, which is cache ( ADR 0045 ). It generalises
// `errand.download` ( ADR 0013 ): `errand.local_path( address )` gives the path of that data on the machine that asks.
//
//	errand://MACHINE/abs/path     a file or a directory on a machine errand knows ( `errand machines` )
//	http(s)://…                   a file at a URL
//	file:///abs/path              a path of the machine that asks: as it is
//
// An address is resolved to ( the file system that holds it, its path there ), and kept in that form. Its identity is
// the sha256 of its contents, computed once at the source by that machine's agent and kept with size and mtime; a
// directory's is the hash of its manifest. Where the machine that asks sees the source itself ( the same file system ),
// nothing is copied: the source's path is given as it is. Otherwise the copy goes into one cache per file system,
// errand's own, outside any project:
//
//	<errand's directory>/held/                       a directory of errand's caches, in the registry of ADR 0022
//	    data/                                        the copies: a cache of ADR 0020's format, whose writer is errand
//	        <sha256>/<name>                          a file, or a directory, under what it holds
//	        errand-cache-journal/  errand-cache.json its entries, one per copy: size, last use
//	        by-address/<key>.json                    what an address gave last ( the copy served when its source is away )
//	        .errand-work/files/<sha256>              a file arrived whole, until its copy is laid out
//	        .errand-work/parts/<sha256>[.state]      a file on its way, and where its hash stood: taken up again by blocks
//	        .errand-work/transfers/<key>.json        what is under way, and how it is reached: seen, and taken up again
//	        .errand-work/locks/<key>/                one transfer of an address at a time ( `mkdir` )
//	    hashes/<key>.json                            what this machine's sources hold, hashed once per size and mtime
//
// Bytes cross from agent to agent ( ADR 0006's frames, never HTTP: ADR 0043 ): straight from the source's machine when
// the machine that asks can reach it, else through whoever follows the run ( the laptop ), which only passes them on.
// The transfer is the agent's that asks: it holds the parts, and takes them up again after a cut. Nothing is removed
// by itself: a copy goes by hand ( `errand caches --unused DAYS`, the storage tab ).
package data
