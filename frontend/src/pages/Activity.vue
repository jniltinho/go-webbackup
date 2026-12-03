<script setup>
// Jobs and their runs on one screen: what is configured above, what ran and is running below. A role that reads the
// activity but not the configuration (report) sees the runs alone.
import { ref } from 'vue'
import { can } from '../api'
import Jobs from './Jobs.vue'
import Runs from './Runs.vue'

const runs = ref(null)
</script>

<template>
  <Jobs v-if="can('config')" @changed="runs?.load()" />
  <Runs ref="runs" :embedded="can('config')" />
</template>
