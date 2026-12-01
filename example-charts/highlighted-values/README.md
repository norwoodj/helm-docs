# Highlighted values

This shows how to highlight default values in the HTML values table with the `highlight` function.

## Values

<table>
	<thead>
		<th>Key</th>
		<th>Type</th>
		<th>Default</th>
		<th>Description</th>
	</thead>
	<tbody>
		<tr>
			<td>controller</td>
			<td>object</td>
			<td><pre style="background-color:#f7f7f7;-webkit-text-size-adjust:none"><code><span style="display:flex"><span><span style="color:#0550ae">replicas</span><span style="color:#1f2328">:</span><span style="color:#fff"> </span><span style="color:#0550ae">2</span></span></span></code></pre></td>
			<td>Controller configuration</td>
		</tr>
		<tr>
			<td>filter</td>
			<td>string</td>
			<td><pre style="background-color:#f7f7f7;-webkit-text-size-adjust:none"><code><span style="display:flex"><span>nil</span></span></code></pre></td>
			<td>Generated default of an empty value with a notation type</td>
		</tr>
		<tr>
			<td>fullname</td>
			<td>string</td>
			<td><pre style="background-color:#f7f7f7;-webkit-text-size-adjust:none"><code><span style="display:flex"><span>`name` or `release`</span></span></code></pre></td>
			<td>Default with literal backticks in a named comment</td>
		</tr>
		<tr>
			<td>message</td>
			<td>string</td>
			<td><pre style="background-color:#f7f7f7;-webkit-text-size-adjust:none"><code><span style="display:flex"><span><span style="color:#0a3069">&#34;use `order` table&#34;</span></span></span></code></pre></td>
			<td>Generated default with backticks</td>
		</tr>
		<tr>
			<td>name</td>
			<td>string</td>
			<td><pre style="background-color:#f7f7f7;-webkit-text-size-adjust:none"><code><span style="display:flex"><span>`name` or `fullname`</span></span></code></pre></td>
			<td>Default with literal backticks</td>
		</tr>
		<tr>
			<td>namespace</td>
			<td>string</td>
			<td><pre style="background-color:#f7f7f7;-webkit-text-size-adjust:none"><code><span style="display:flex"><span>`&#34;default&#34;`</span></span></code></pre></td>
			<td>Default, which looks like a generated one</td>
		</tr>
		<tr>
			<td>query</td>
			<td>sql</td>
			<td><pre style="background-color:#f7f7f7;-webkit-text-size-adjust:none"><code><span style="display:flex"><span><span style="color:#cf222e">SELECT</span><span style="color:#fff"> </span><span style="color:#0550ae">*</span><span style="color:#fff"> </span><span style="color:#cf222e">FROM</span><span style="color:#fff"> </span><span style="color:#0550ae">`</span><span style="color:#cf222e">order</span><span style="color:#0550ae">`</span></span></span></code></pre></td>
			<td>Query with literal backticks</td>
		</tr>
	</tbody>
</table>
