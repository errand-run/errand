// chan in JavaScript: the conformance vectors ( the same file as Python's and the reference's ), and the copy is chan's.
import assert from "node:assert/strict";
import { readFileSync, existsSync } from "node:fs";
import { createHash } from "node:crypto";
import { homedir } from "node:os";
import { join } from "node:path";
import chan from "./chan.cjs";

const vectors = new URL( "../tests/chan/cases.json", import.meta.url ).pathname;
const cases = JSON.parse( readFileSync( vectors, "utf8" ) );
for ( const c of cases ) {
  assert.deepEqual( chan.parse( c.text ), c.records, `parse: ${c.name}` );
  assert.deepEqual( chan.parse( chan.encode( c.records ) ), c.records, `round trip: ${c.name}` );
  const p = new chan.Parser(), got = [];
  for ( const line of c.text.split( "\n" ) ) got.push( ...p.feed( line ) );
  assert.deepEqual( got.concat( p.flush() ), c.records, `incremental: ${c.name}` );
}
// the encoder of the reference and this one write the same text: errand's Python writes it for a viewer to read in JS
assert.equal( chan.encode( [ { name: "step", tag: null, value: "x", fields: { done: [ { value: "2/200", fields: {} } ] } } ] ),
              "step".padEnd( 14 ) + " | x\n" + " done".padEnd( 14 ) + " | 2/200" );

// what the page draws with: chan's renderer, as it comes out of an error
const html = chan.renderText( "error[n3] | operands\n message | no\n at | f.tl:2:5-6\n source | 2 | a + b\n help | h\nplain", "html", {} );
assert.match( html, /<div class="chan">/ );
assert.match( html, /data-at="f\.tl:2:5"/ );
assert.match( html, /class="l raw">plain</ );
assert.ok( chan.CSS.includes( ".chan" ) );

// the copies are the project's, when chan is beside: its vectors, and its JavaScript ( chan.cjs is js/chan.js as it is )
const sha = p => createHash( "sha256" ).update( readFileSync( p ) ).digest( "hex" );
const beside = join( homedir(), "Projects", "chan" );
if ( existsSync( join( beside, "js", "chan.js" ) ) ) {
  assert.equal( sha( vectors ), sha( join( beside, "vectors", "cases.json" ) ), "lib/tests/chan/cases.json is not chan's vectors: copy it again" );
  assert.equal( sha( new URL( "./chan.cjs", import.meta.url ).pathname ), sha( join( beside, "js", "chan.js" ) ), "lib/node/chan.cjs is not chan's js/chan.js: copy it again" );
}
console.log( `chan: ${cases.length} vectors ok` );
