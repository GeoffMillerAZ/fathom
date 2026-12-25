export type usedType = string;
export type deadType = string;
export interface usedInterface { a: number }
export interface deadInterface { a: number }
export enum usedEnum { A }
export enum deadEnum { A }
export const enum usedConstEnum { A }
export const enum deadConstEnum { A }
export namespace usedNamespace { export const deadInner = 1 }
export namespace deadNamespace { export const usedInner = 1 }
export module deadModule { export const a = 1 }
export declare const usedDeclared: number, deadDeclared: number;
export declare function usedDeclaredFn(): void;
export declare function deadDeclaredFn(): void;
export declare class usedDeclaredClass {}
export declare class deadDeclaredClass {}
export declare namespace deadDeclaredNamespace {}
export declare enum deadDeclaredEnum {}
export abstract class usedAbstract {}
export abstract class deadAbstract {}
export class usedClass<T> {}
export class deadClass<T> implements usedInterface { a = 1 }
export function usedOverload(a: string): void;
export function usedOverload(a: any) {}
export function deadOverload(a: string): void;
export function deadOverload(a: any) {}
export interface usedMerged { a: number }
export const usedMerged = 1;
export interface deadMerged { a: number }
export const deadMerged = 1;
export const usedConst = <const>["a"], deadConst = 1;
export type usedGeneric<T> = T;
export type deadGeneric<T> = T;
