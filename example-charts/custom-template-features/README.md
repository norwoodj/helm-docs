# CUSTOM-TEMPLATE-FEATURES

Custom banner for custom-template-features

## Annotations

- artifacthub.io/license: Apache-2.0
- category: Demo

## Markdown Values

### Metadata

| Key | Type | Default | Description | Example |
|-----|------|---------|-------------|---------|
| labels | object | <pre lang="json">{<br/>  &#34;app&#34;: &#34;demo&#34;,<br/>  &#34;tier&#34;: &#34;api&#34;<br/>}</pre> | **Labels** applied to each `Pod`. | {team: platform} |

### Health

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| readinessProbe | yaml | <pre lang="yaml">httpGet:<br/>    path: /ready<br/>    port: 8080</pre> | Configure the [readiness probe](https://kubernetes.io/docs/concepts/workloads/pods/probes/). |

## HTML Values

<h3>Metadata</h3>
<table>
	<thead>
		<th>Key</th>
		<th>Type</th>
		<th>Default</th>
		<th>Description</th>
		<th>Example</th>
	</thead>
	<tbody>
		<tr>
			<td>labels</td>
			<td>object</td>
			<td><pre lang="json">
{
  "app": "demo",
  "tier": "api"
}
</pre>
</td>
			<td><p><strong>Labels</strong> applied to each <code>Pod</code>.</p>
</td>
			<td><pre>{team: platform}</pre></td>
		</tr>
	</tbody>
</table>
<h3>Health</h3>
<table>
	<thead>
		<th>Key</th>
		<th>Type</th>
		<th>Default</th>
		<th>Description</th>
	</thead>
	<tbody>
		<tr>
			<td>readinessProbe</td>
			<td>yaml</td>
			<td><pre lang="yaml">
httpGet:
    path: /ready
    port: 8080

</pre>
</td>
			<td><p>Configure the <a href="https://kubernetes.io/docs/concepts/workloads/pods/probes/" target="_blank">readiness probe</a>.</p>
</td>
		</tr>
	</tbody>
</table>
