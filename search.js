// JavaScript 1.0, for Netscape 2 and later: no arrays, regexps, === or the like.
// Never a "greater than" sign or two dashes in a row: browsers without
// JavaScript would end the comment around this and show the rest as text.
var q = "", n = 0, on = false, list = false;

function tag(s) { document.write("<" + s + unescape("%3E")); }

// query reads ?q= and leaves out what norm in search.go does
function query() {
  var ok = "abcdefghijklmnopqrstuvwxyz0123456789. ";
  var s = location.search, t = "", i, ch;
  if (s.substring(0, 3) != "?q=") return;
  i = s.indexOf("&");
  if (i != -1) s = s.substring(0, i);
  for (i = 3; i < s.length; i++) {
    ch = s.charAt(i);
    if (ch == "+") ch = " ";
    t += ch;
  }
  t = unescape(t);
  document.forms[0].q.value = t;
  t = t.toLowerCase();
  for (i = 0; i < t.length; i++) {
    ch = t.charAt(i);
    if (ok.indexOf(ch) != -1) q += ch;
  }
}

// hit tells if text has every word of the query, like has in search.go
function hit(text) {
  var i = 0, j, w, found = false;
  while (i < q.length) {
    j = q.indexOf(" ", i);
    if (j == -1) j = q.length;
    if (i < j) {
      w = q.substring(i, j);
      if (w.charAt(0) < "a") w = " " + w;
      if (text.indexOf(w) == -1) return false;
      found = true;
    }
    i = j + 1;
  }
  return found;
}

// c is a card and l is a link on it, the same html as in index.tmpl
function c(text, title, img, ext, w, h) {
  on = hit(text);
  if (!on) return;
  if (n == 0) tag('table class="gallery" width="100%" border="0" cellspacing="12" cellpadding="8"');
  else end();
  if (n % cols == 0) tag('tr valign="top"');
  n++;
  tag('td class="card" width="' + width + '%" bgcolor="#FFFFFF"');
  if (img != "") {
    tag('a class="shot" href="' + img + ext + '" style="-' + '-big: url(' + img + '_m.jpg)"');
    tag('img src="' + img + '_t.jpg" width="' + w + '" height="' + h + '" alt="' + title + '" border="0"');
    tag('/a');
  } else {
    tag('div class="noshot" title="' + title + '"');
    tag('/div');
  }
  tag('div class="name"');
  tag('b');
  document.write(title);
  tag('/b');
  tag('/div');
  list = false;
}

function l(name, url) {
  if (!on) return;
  if (!list) tag('ul type="square"');
  list = true;
  tag('li');
  tag('a href="' + url + '"');
  document.write(name);
  tag('/a');
}

function end() {
  if (list) tag('/ul');
  tag('/td');
  if (n % cols == 0) tag('/tr');
}

function done() {
  var i;
  if (n != 0) {
    end();
    if (n % cols != 0) {
      for (i = n % cols; i < cols; i++) {
        tag('td class="pad" width="' + width + '%"');
        tag('/td');
      }
      tag('/tr');
    }
    tag('/table');
  }
  if (q == "") return;
  tag('div class="bottom"');
  tag('p');
  tag('b');
  document.write(n + " found");
  tag('/b');
  tag('/div');
}

query();
