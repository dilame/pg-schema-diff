<script setup lang="ts">
import { useData } from 'vitepress'

const { theme } = useData()
const paragraphs: string[] = theme.value.footerParagraphs
</script>

<template>
  <footer class="site-footer">
    <p v-for="paragraph in paragraphs" :key="paragraph" v-html="paragraph" />
  </footer>
</template>
