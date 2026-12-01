<script setup lang="ts">
// Adapted from Inspira UI NumberTicker. License accompanies this directory.
import {computed,ref,watch} from 'vue';
import {TransitionPresets,useElementVisibility,usePreferredReducedMotion,useTransition} from '@vueuse/core';

const props=defineProps<{value:number}>();
const element=ref<HTMLSpanElement>();
const visible=useElementVisibility(element);
const shown=ref(false);
watch(visible, value=>{if(value) shown.value=true});
const target=computed(()=>shown.value?props.value:0);
const reduced=usePreferredReducedMotion();
const value=useTransition(target,{
  duration:220, transition:TransitionPresets.easeOutCubic,
  disabled:computed(()=>reduced.value==='reduce')
});
const number=new Intl.NumberFormat('id-ID',{maximumFractionDigits:0});
</script>
<template><span ref="element" class="report-count"><span aria-hidden="true">{{number.format(reduced==='reduce'?props.value:value)}}</span><span class="report-count-accessible">{{number.format(props.value)}} laporan</span></span></template>
