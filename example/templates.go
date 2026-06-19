package main

// This file holds the EJS templates exercised by the demo server, one per
// capability, plus a larger combined dashboard. They mirror the ejs4go example
// so the two engines can be compared on identical input.

const tmplText = `<!doctype html><h1>goejs demo</h1>
<p>Native EJS — no JavaScript runtime. POST to /render/* or /dashboard.</p>`

const tmplEscaped = `<p><%= message %></p>`

const tmplRaw = `<div><%- html %></div>`

const tmplEval = `<ul><% for (var i = 1; i <= n; i++) { %><li>item <%= i %></li><% } %></ul>`

const tmplComment = `before<%# this comment never renders %>after`

const tmplLiteral = `Write a tag like <%%= value %%> to print a value.`

const tmplTrim = `<% items.forEach(function(it){ -%>
- <%= it %>
<% }) -%>
done`

const tmplSlurp = `LEFT   <%_ var x = 1 _%>   RIGHT`

const tmplRmWhitespace = `  <% var z = 1 %>
  <%= z %>  text  `

const tmplCustomDelim = `Hello [%= name %], you have [%= count %] messages.`

const tmplStrict = `<%= locals.greeting %>, <%= locals.who %>!`

const tmplInclude = `<section><%- include('status', { status: status }) %></section>`

const tmplNestedInclude = `<table>
<% users.forEach(function(u){ -%>
<%- include('user-row', { user: u }) %>
<% }) -%>
</table>`

// tmplRealJS exercises a broad slice of the native interpreter.
const tmplRealJS = `<%
  var nums  = data.numbers;
  var total = nums.reduce(function(a, b){ return a + b; }, 0);
  var evens = nums.filter(function(n){ return n % 2 === 0; });
  var word  = data.word;
-%>
count=<%= nums.length %>
sum=<%= total %>
evens=<%= evens.join(",") %>
max=<%= Math.max.apply(null, nums) %>
upper=<%= word.toUpperCase() %>
reversed=<%= word.split("").reverse().join("") %>
json=<%- JSON.stringify({ n: nums.length, total: total, word: word }) %>
parity=<%= total % 2 === 0 ? "even" : "odd" %>`

const tmplBadSyntax = `<%= oops` // unterminated tag

const tmplBadRuntime = `<%= notDefined.field %>` // property access on undefined

// tmplDashboard combines many features into one page.
const tmplDashboard = `<!doctype html>
<html>
<head><title><%= title %></title></head>
<body>
  <h1><%= title %></h1>
  <p>Owner: <%= owner %> · Year: <%= year %></p>
  <p class="note"><%= note %></p>

  <h2>Users (<%= users.length %>)</h2>
  <table>
    <tr><th>#</th><th>Name</th><th>Score</th><th>Status</th></tr>
    <% users.forEach(function(u, i){ -%>
    <tr>
      <td><%= i + 1 %></td>
      <td><%= u.name %></td>
      <td><%= u.score %></td>
      <td><%= u.active ? "active" : "inactive" %></td>
    </tr>
    <% }) -%>
  </table>

  <%
    var scores = users.map(function(u){ return u.score; });
    var avg = scores.reduce(function(a, b){ return a + b; }, 0) / scores.length;
  -%>
  <p>Average score: <%= avg.toFixed(1) %></p>
  <p>Top scorer: <%= users.slice().sort(function(a,b){ return b.score - a.score; })[0].name %></p>

  <footer>Rendered natively by goejs at literal <%%= delimiters %%>.</footer>
</body>
</html>`

// partials backs all include() calls.
var partials = map[string]string{
	"status.ejs":   `<span class="badge"><%= status %></span>`,
	"user-row.ejs": `<tr><td><%= user.name %></td><td><%= user.score %></td></tr>`,
}
