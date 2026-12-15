<script setup lang="ts">
import {data as sections} from '../config.data'
</script>

<template>
	<div class="cria-config">
		<section v-for="section in sections" :key="section.key">
			<h2 :id="section.key" tabindex="-1">
				{{ section.key }}
				<a class="header-anchor" :href="`#${section.key}`" :aria-label="`Permalink to ${section.key}`">&#8203;</a>
			</h2>
			<p v-if="section.comment" class="cria-config__comment">{{ section.comment }}</p>
			<div v-for="option in section.options" :key="option.path" class="cria-config__option">
				<p class="cria-config__path"><code>{{ option.path }}</code></p>
				<p v-if="option.comment" class="cria-config__comment">{{ option.comment }}</p>
				<dl>
					<dt>Default</dt>
					<dd><code v-if="option.default">{{ option.default }}</code><span v-else>none</span></dd>
					<dt>Environment</dt>
					<dd><code>{{ option.env }}</code></dd>
				</dl>
			</div>
		</section>
	</div>
</template>
